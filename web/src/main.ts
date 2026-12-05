import { mount } from 'svelte'
import './app.css'
import App from './App.svelte'

// Follow the system light/dark setting, including changes while the page is open.
const darkQuery = window.matchMedia('(prefers-color-scheme: dark)')
const applyTheme = () => document.documentElement.classList.toggle('dark', darkQuery.matches)
applyTheme()
darkQuery.addEventListener('change', applyTheme)

const app = mount(App, {
  target: document.getElementById('app')!,
})

export default app
