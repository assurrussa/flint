import { createApp } from 'vue'
import DraftList from './DraftList.vue'
import WizardExample from './WizardExample.vue'
import './preview'

createApp(location.hash === '#wizard' ? WizardExample : DraftList).mount('#app')
