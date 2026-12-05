import { mount } from 'svelte'
import './app.css'
import './touch.css'
// Applies the chosen light/dark/system theme and follows changes while the page is open.
import './lib/theme.svelte'
import App from './App.svelte'

const app = mount(App, {
  target: document.getElementById('app')!,
})

export default app
