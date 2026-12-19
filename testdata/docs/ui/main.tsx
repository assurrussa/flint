import { createRoot } from 'react-dom/client'
import DraftList from './DraftList'
import './preview'

createRoot(document.getElementById('app')!).render(<DraftList />)
