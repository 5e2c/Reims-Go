import React from 'react'
import ReactDOM from 'react-dom/client'
import { App } from './App'
import { applyCachedThemeTokensSync } from './lib/themeEngine'
import './styles/app.css'

// Inline cached theme tokens before first paint to prevent FOUC (§5.1).
applyCachedThemeTokensSync()

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
)
