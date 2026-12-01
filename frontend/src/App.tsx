import { useState } from 'react';
import { AppShell } from './components/AppShell';
import { useAnalytics } from './hooks/useAnalytics';
import { useDesktopRuntime } from './hooks/useDesktopRuntime';
import { useTheme } from './hooks/useTheme';
import { CapabilitiesPage } from './pages/CapabilitiesPage';
import { ConnectionsPage } from './pages/ConnectionsPage';
import { HomePage } from './pages/HomePage';
import { SettingsPage } from './pages/SettingsPage';
import type { NavTab } from './types/desktop';

/**
 * AgentHand 桌面控制台根组件
 * @returns 根应用界面
 */
export function App() {
  const [activeTab, setActiveTab] = useState<NavTab>('home');
  const { theme, setTheme } = useTheme();
  const runtime = useDesktopRuntime();
  const snapshot = runtime.snapshot;
  // 活动监控仅在停留在主页且服务运行时轮询，避免停用状态下无效刷新
  const { analytics, lastUpdated, refresh: refreshAnalytics } = useAnalytics(
    activeTab === 'home' && Boolean(snapshot?.running),
  );

  return (
    <AppShell
      activeTab={activeTab}
      onSelectTab={setActiveTab}
      running={snapshot?.running ?? false}
      starting={snapshot?.starting ?? false}
      hasError={Boolean(snapshot?.last_error)}
      tunnelRunning={snapshot?.tunnel.running ?? false}
      tunnelConnected={Boolean(
        snapshot?.tunnel.running &&
          (snapshot.tunnel.connected || (snapshot.tunnel.mode === 'quick' && snapshot.tunnel.public_url)),
      )}
      version={snapshot?.version ?? '0.0.0-dev'}
      notice={runtime.notice}
      onDismissNotice={runtime.clearNotice}
    >
      {runtime.loading || !snapshot ? (
        <div className="flex h-64 items-center justify-center text-[13px] text-slate-400">
          正在连接 AgentHand 运行时...
        </div>
      ) : (
        <>
          {activeTab === 'home' && (
            <HomePage
              snapshot={snapshot}
              analytics={analytics}
              lastUpdated={lastUpdated}
              busyAction={runtime.busyAction}
              onStart={runtime.startService}
              onStop={runtime.stopService}
              onRestart={runtime.restartService}
              onRefreshAnalytics={refreshAnalytics}
              onOpenDirectory={runtime.openDirectory}
              onNavigate={setActiveTab}
            />
          )}
          {activeTab === 'connections' && (
            <ConnectionsPage
              snapshot={snapshot}
              busyAction={runtime.busyAction}
              onStartService={runtime.startService}
              onSaveConfig={runtime.saveConfig}
              onStartTunnel={runtime.startTunnel}
              onStopTunnel={runtime.stopTunnel}
              onRegenerateCredential={runtime.regenerateCredential}
              onCheckAndUpdateCloudflared={runtime.checkAndUpdateCloudflared}
              onUninstallCloudflared={runtime.uninstallCloudflared}
              onTestPublicEndpoint={runtime.testPublicEndpoint}
            />
          )}
          {activeTab === 'capabilities' && (
            <CapabilitiesPage
              snapshot={snapshot}
              busyAction={runtime.busyAction}
              onSaveConfig={runtime.saveConfig}
              onOpenDirectory={runtime.openDirectory}
              onNotify={runtime.notify}
            />
          )}
          {activeTab === 'settings' && (
            <SettingsPage
              snapshot={snapshot}
              theme={theme}
              busyAction={runtime.busyAction}
              onChangeTheme={setTheme}
              onSaveConfig={runtime.saveConfig}
              onToggleAutoStart={runtime.toggleAutoStart}
              onOpenDirectory={runtime.openDirectory}
            />
          )}
        </>
      )}
    </AppShell>
  );
}

export default App;
