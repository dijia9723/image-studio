import React from 'react'
import ReactDOM from 'react-dom/client'
import { appName, loadDesktopRuntime } from '@/lib/desktopRuntime'
import App from './App'
import './index.css'

document.title = appName
loadDesktopRuntime()

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
)
