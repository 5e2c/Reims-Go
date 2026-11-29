import { Download } from 'lucide-react'
import React, { Suspense, lazy, useEffect, useState } from 'react'
import { I18nKey, t } from '../i18n'
import { findOptimization, optBadgeClass, optStatusLabel } from '../lib/optimizations'
import { AppState, AppUpdateInfo, Locale } from '../types'
import { Button } from '../ui/controls'
import { Segmented, Switch } from '../ui/settings'
import { api } from '../wails'

const PluginsSection = lazy(() => import('./PluginsSection').then((m) => ({ default: m.PluginsSection })))

export type ThemeMode = 'light' | 'dark' | 'system'

interface Props {
  state: AppState
  locale: Locale
  themeMode: ThemeMode
  appearance?: 'light' | 'dark'
  onThemeMode: (mode: ThemeMode) => void
  onThemeChanged?: () => void
  onSetLocale: (l: Locale) => void
  onRefresh: () => void
  onError: (title: string, e: unknown) => void
}

export const AppSettingsPage: React.FC<Props> = ({
  state, locale, themeMode, appearance = 'light', onThemeMode, onThemeChanged, onSetLocale, onRefresh, onError,
}) => {
  const tr = (k: I18nKey, v?: Record<string, string | number>) => t(locale, k, v)
  const { host, config, optimizations } = state
  const [appUpdate, setAppUpdate] = useState<AppUpdateInfo | null>(null)
  const [checkingUpdate, setCheckingUpdate] = useState(false)
  const [updateErr, setUpdateErr] = useState('')

  const pcoreOpt = findOptimization(optimizations, 'pcore_pin')

  const runUpdateCheck = async (force: boolean) => {
    setCheckingUpdate(true)
    setUpdateErr('')
    try {
      const info = await api.CheckAppUpdate(force)
      setAppUpdate(info)
    } catch (e) {
      setUpdateErr(String(e).replace(/^Error:\s*/, ''))
    } finally {
      setCheckingUpdate(false)
    }
  }

  useEffect(() => {
    void runUpdateCheck(false)
  }, [])

  const guard = (fn: () => Promise<unknown>) => async () => {
    try {
      await fn()
      onRefresh()
    } catch (e) {
      onError(tr('failGeneric'), e)
    }
  }

  const pickDataRoot = guard(async () => {
    const dir = await api.PickDirectory(tr('hostDataRoot'))
    if (dir) await api.SetDataRoot(dir)
  })

  return (
    <div className="page rg-p-settings">
      <header className="page-head">
        <div className="page-title"><h1>{tr('sidebarSettings')}</h1></div>
      </header>

      <section className="section">
        <div className="section-title">{tr('settingsGeneral')}</div>
        <div className="list">
          <div className="row">
            <div className="row-main">
              <div className="row-title">{tr('hostDataRoot')}</div>
              <div className="row-sub mono">{config.data_root}</div>
            </div>
            <div className="row-right"><Button onClick={pickDataRoot}>{tr('choose')}</Button></div>
          </div>
          <div className="row">
            <div className="row-main">
              <div className="row-title">
                {tr('autoPinPCores')}
                <span className={`badge ${optBadgeClass(pcoreOpt?.status)}`}>
                  {optStatusLabel(locale, pcoreOpt?.status)}
                </span>
              </div>
              <div className="row-sub">
                {pcoreOpt?.supported
                  ? tr('optPCoreSub', { detail: pcoreOpt.detail ?? `${host.p_core_count}P+${host.e_core_count}E` })
                  : tr('optPCoreUnavailable')}
              </div>
            </div>
            <div className="row-right">
              <Switch
                label={tr('autoPinPCores')}
                disabled={!pcoreOpt?.supported}
                checked={!!pcoreOpt?.supported && config.auto_pin_pcores}
                onChange={(checked) => guard(() => api.SetAutoPinPCores(checked))()}
              />
            </div>
          </div>
          <div className="row">
            <div className="row-main">
              <div className="row-title">{tr('minimizeToTray')}</div>
              <div className="row-sub">{tr('minimizeToTraySub')}</div>
            </div>
            <div className="row-right">
              <Switch
                label={tr('minimizeToTray')}
                checked={config.minimize_to_tray !== false}
                onChange={(checked) => guard(() => api.SetMinimizeToTray(checked))()}
              />
            </div>
          </div>
        </div>
      </section>

      <section className="section">
        <div className="section-title">{tr('settingsAppearance')}</div>
        <div className="list">
          <div className="row">
            <div className="row-main"><div className="row-title">{tr('themeLabel')}</div></div>
            <div className="row-right">
              <Segmented
                label={tr('themeLabel')}
                value={themeMode}
                onChange={onThemeMode}
                options={[
                  { value: 'light', label: tr('themeLight') },
                  { value: 'dark', label: tr('themeDark') },
                  { value: 'system', label: tr('themeSystem') },
                ]}
              />
            </div>
          </div>
          <div className="row">
            <div className="row-main"><div className="row-title">{tr('language')}</div></div>
            <div className="row-right">
              <Segmented
                label={tr('language')}
                value={locale}
                onChange={onSetLocale}
                options={[
                  { value: 'zh-CN', label: '中文' },
                  { value: 'en-US', label: 'English' },
                ]}
              />
            </div>
          </div>
        </div>
      </section>

      <Suspense fallback={null}>
        <PluginsSection
          locale={locale}
          appearance={appearance}
          safeMode={state.safe_mode}
          onRefresh={onRefresh}
          onError={onError}
          onThemeChanged={onThemeChanged}
        />
      </Suspense>

      <section className="section">
        <div className="section-title">{tr('settingsAbout')}</div>
        <div className="list">
          <div className="row">
            <div className="row-main">
              <div className="row-title">
                {tr('appVersionTitle')} <span className="mono">{state.app_version ?? appUpdate?.current ?? 'v0.2.2'}</span>
                {appUpdate && !appUpdate.has_update && (
                  <span className="badge badge-ok">{tr('appUpToDate')}</span>
                )}
              </div>
              {appUpdate?.has_update ? (
                <div className="row-sub">{tr('appUpdateAvailable', { v: appUpdate.latest })}</div>
              ) : updateErr ? (
                <div className="row-sub" title={updateErr}>{tr('appUpdateLookupFailed')}</div>
              ) : null}
            </div>
            <div className="row-right">
              {appUpdate?.has_update && (appUpdate.page_url || appUpdate.download_url) ? (
                <Button
                  variant="primary"
                  icon={<Download size={14} aria-hidden="true" />}
                  onClick={() => guard(() => api.OpenURL(appUpdate.page_url || appUpdate.download_url || ''))()}
                >
                  {tr('appDownloadUpdate')}
                </Button>
              ) : (
                <Button busy={checkingUpdate} onClick={() => void runUpdateCheck(true)}>
                  {tr('appCheckUpdate')}
                </Button>
              )}
            </div>
          </div>
        </div>
      </section>
    </div>
  )
}
