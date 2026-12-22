import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import App from './App.jsx'
import './theme.css'

createRoot(document.getElementById('root')).render(<StrictMode><App /></StrictMode>)

// The service worker only keeps the app shell for opening offline. It is
// left out in development, where a cached shell would hide edits.
if ('serviceWorker' in navigator && import.meta.env.PROD) {
  window.addEventListener('load', () => { navigator.serviceWorker.register('/sw.js').catch(() => {}) })
}
