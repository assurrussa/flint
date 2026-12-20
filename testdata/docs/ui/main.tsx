import { createRoot } from 'react-dom/client'
import DraftList from './DraftList'
import WizardExample from './WizardExample'
import './preview'

createRoot(document.getElementById('app')!).render(location.hash === '#wizard' ? <WizardExample /> : <DraftList />)
