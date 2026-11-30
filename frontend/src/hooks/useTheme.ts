import { useCallback, useEffect, useState } from 'react';
import type { ThemeMode } from '../types/desktop';

const THEME_STORAGE_KEY = 'agenthand.ui.theme';

/**
 * 读取本地持久化的主题偏好
 * @returns 主题模式（system / light / dark）
 */
function readInitialTheme(): ThemeMode {
  try {
    const saved = window.localStorage.getItem(THEME_STORAGE_KEY);
    if (saved === 'light' || saved === 'dark' || saved === 'system') {
      return saved;
    }
  } catch {
    // 忽略受限环境下的存储读取异常
  }
  return 'system';
}

/**
 * 管理应用外观主题（浅色 / 深色 / 跟随系统）并实时同步到文档根节点
 * @returns 当前主题模式与切换方法
 */
export function useTheme(): { theme: ThemeMode; setTheme: (mode: ThemeMode) => void } {
  const [theme, setThemeState] = useState<ThemeMode>(readInitialTheme);

  useEffect(() => {
    const media = window.matchMedia('(prefers-color-scheme: dark)');

    const applyTheme = () => {
      const isDark = theme === 'dark' || (theme === 'system' && media.matches);
      document.documentElement.classList.toggle('dark', isDark);
    };

    applyTheme();
    media.addEventListener('change', applyTheme);
    return () => media.removeEventListener('change', applyTheme);
  }, [theme]);

  const setTheme = useCallback((mode: ThemeMode) => {
    setThemeState(mode);
    try {
      window.localStorage.setItem(THEME_STORAGE_KEY, mode);
    } catch {
      // 忽略持久化异常，保证界面状态仍可切换
    }
  }, []);

  return { theme, setTheme };
}
