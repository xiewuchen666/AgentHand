#!/usr/bin/env bash
# 一键构建 macOS 桌面版 AgentHand.app、生成高清圆角 iconfile.icns、Ad-hoc 签名并打包 .dmg 与 .zip。
# 用法：
#   ./scripts/build-macos.sh [arm64|amd64|universal] [version]
# 示例：
#   ./scripts/build-macos.sh arm64 1.0.0
set -euo pipefail

ARCH="${1:-arm64}"
VERSION="${2:-0.0.0-dev}"
GITHUB_REPO="${AGENTHAND_GITHUB_REPO:-xiewuchen666/AgentHand}"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

cd "$REPO_ROOT"
export PATH="$(go env GOPATH)/bin:/opt/homebrew/bin:$PATH"

COMMIT="$(git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
LDFLAGS="-s -w -X agenthand/internal/buildinfo.Version=${VERSION} -X agenthand/internal/buildinfo.Commit=${COMMIT} -X agenthand/internal/buildinfo.BuildDate=${BUILD_DATE} -X agenthand/internal/buildinfo.GitHubRepo=${GITHUB_REPO}"

echo "==> [1/5] 构建 React 前端..."
(cd frontend && npm install && npm run build)

echo "==> [2/5] 构建 macOS 桌面端 (darwin/${ARCH})..."
rm -rf build/bin/AgentHand.app
wails build -skipbindings -s -platform "darwin/${ARCH}" -ldflags "${LDFLAGS}"

echo "==> [3/5] 使用圆角浅底高清图标生成 iconfile.icns..."
ICONSET="$(mktemp -d)/AgentHand.iconset"
mkdir -p "$ICONSET"
SRC_PNG="assets/agenthand-appicon-1024.png"
for sz in 16 32 128 256 512; do
  sips -z "$sz" "$sz" "$SRC_PNG" --out "$ICONSET/icon_${sz}x${sz}.png" >/dev/null
  sz2=$((sz * 2))
  sips -z "$sz2" "$sz2" "$SRC_PNG" --out "$ICONSET/icon_${sz}x${sz}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o build/bin/AgentHand.app/Contents/Resources/iconfile.icns
rm -rf "$(dirname "$ICONSET")"

echo "==> [4/5] 校验 Info.plist 并进行代码签名..."
if [ "$VERSION" != "0.0.0-dev" ]; then
  /usr/libexec/PlistBuddy -c "Set :CFBundleVersion ${VERSION}" build/bin/AgentHand.app/Contents/Info.plist
  /usr/libexec/PlistBuddy -c "Set :CFBundleShortVersionString ${VERSION}" build/bin/AgentHand.app/Contents/Info.plist
fi
plutil -lint build/bin/AgentHand.app/Contents/Info.plist
xattr -cr build/bin/AgentHand.app

# 优先使用环境变量或本机钥匙串中的稳定签名证书（如 AgentHand Local），避免重编后 macOS TCC 权限失效；
# 若未配置证书则回退为 Ad-hoc 签名。
SIGN_IDENTITY="${APPLE_CODESIGN_IDENTITY:-}"
if [ -z "$SIGN_IDENTITY" ] && security find-identity -v -p codesigning 2>/dev/null | grep -q "AgentHand Local"; then
  SIGN_IDENTITY="AgentHand Local"
fi
if [ -n "$SIGN_IDENTITY" ]; then
  echo "使用稳定证书签名: ${SIGN_IDENTITY}"
  codesign --force --deep --sign "$SIGN_IDENTITY" build/bin/AgentHand.app
else
  echo "未检测到稳定代码签名证书，使用 Ad-hoc 签名（同一构建包内授权持久，重编后需重新授权）"
  codesign --force --deep --sign - build/bin/AgentHand.app
fi
codesign --verify --deep --strict build/bin/AgentHand.app

echo "==> [5/5] 打包 .zip 与 .dmg 到 dist/..."
mkdir -p dist
ZIP_OUT="dist/AgentHand-v${VERSION}-macos-${ARCH}.zip"
DMG_OUT="dist/AgentHand-v${VERSION}-macos-${ARCH}.dmg"
rm -f "$ZIP_OUT" "$DMG_OUT"

ditto -c -k --sequesterRsrc --keepParent build/bin/AgentHand.app "$ZIP_OUT"

DMG_STAGE="$(mktemp -d)"
cp -R build/bin/AgentHand.app "$DMG_STAGE/AgentHand.app"
ln -s /Applications "$DMG_STAGE/Applications"
hdiutil create -volname "AgentHand" -srcfolder "$DMG_STAGE" -ov -format UDZO "$DMG_OUT"
rm -rf "$DMG_STAGE"

echo ""
echo "构建完成："
ls -lh "$ZIP_OUT" "$DMG_OUT"
