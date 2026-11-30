import { useState } from 'react';
import { AppShell } from './components/AppShell';
import { useAnalytics } from './hooks/useAnalytics';
import { useDesktopRuntime } from './hooks/useDesktopRuntime';
import { useTheme } from './hooks/useTheme';
import { ActivityPage } from './pages/ActivityPage';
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
  const { analytics, lastUpdated, refresh: refreshAnalytics } = useAnalytics(
    activeTab === 'activity',
  );

  const snapshot = runtime.snapshot;

  return (
    <AppShell
      activeTab={activeTab}
      onSelectTab={setActiveTab}
      running={snapshot?.running ?? false}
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
              busyAction={runtime.busyAction}
              onStart={runtime.startService}
              onStop={runtime.stopService}
              onRestart={runtime.restartService}
              onNavigate={setActiveTab}
            />
          )}
          {activeTab === 'connections' && (
            <ConnectionsPage
              snapshot={snapshot}
              busyAction={runtime.busyAction}
              onSaveConfig={runtime.saveConfig}
              onStartTunnel={runtime.startTunnel}
              onStopTunnel={runtime.stopTunnel}
              onGenerateToken={runtime.generateToken}
            />
          )}
          {activeTab === 'capabilities' && (
            <CapabilitiesPage
              snapshot={snapshot}
              busyAction={runtime.busyAction}
              onSaveConfig={runtime.saveConfig}
              onOpenDirectory={runtime.openDirectory}
            />
          )}
          {activeTab === 'activity' && (
            <ActivityPage
              snapshot={snapshot}
              analytics={analytics}
              lastUpdated={lastUpdated}
              onRefresh={refreshAnalytics}
              onOpenDirectory={runtime.openDirectory}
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
            />
          )}
        </>
      )}
    </AppShell>
  );
}
export default App;
