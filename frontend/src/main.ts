import { createApp } from 'vue'
import './style.css'
import App from './App.vue'
import { installTooltip } from './utils/tooltip'

installTooltip()

createApp(App).mount('#app')
