import { useCallback, useEffect, useState } from 'react';
import { desktopBridge } from '../services/desktop-bridge';
import type { RuntimeAnalytics } from '../types/desktop';

const ANALYTICS_POLL_MS = 2000;

/**
 * 在活动页可见时轮询工具调用与进程资源分析数据
 * @param active 当前活动页是否处于激活状态
 * @returns 实时分析数据与手动刷新方法
 */
export function useAnalytics(active: boolean): {
  analytics: RuntimeAnalytics | null;
  lastUpdated: string;
  refresh: () => Promise<void>;
} {
  const [analytics, setAnalytics] = useState<RuntimeAnalytics | null>(null);
  const [lastUpdated, setLastUpdated] = useState<string>('');

  const refresh = useCallback(async () => {
    try {
      const data = await desktopBridge.getAnalytics();
      setAnalytics(data);
      setLastUpdated(new Date().toLocaleTimeString('zh-CN', { hour12: false }));
    } catch {
      // 忽略单次轮询失败，保留上一帧有效数据
    }
  }, []);

  useEffect(() => {
    if (!active) {
      return;
    }
    void refresh();
    const timer = window.setInterval(() => {
      void refresh();
    }, ANALYTICS_POLL_MS);
    return () => window.clearInterval(timer);
  }, [active, refresh]);

  return { analytics, lastUpdated, refresh };
}
