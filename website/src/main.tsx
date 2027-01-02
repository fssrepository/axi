import { createRoot } from 'react-dom/client'
import { Navigation, Brand, repository } from './components/Navigation'
import { ArrowDown, ArrowUpRight, ArrowUp, BookOpen } from 'lucide-react'
import { Architecture } from './architecture/Architecture'
import { Migration } from './migration/Migration'
import { Research } from './research/Research'
import './styles/base.css'
import './styles/overview.css'

function App() {
  return (
    <>
      <Navigation />
      <main>
        <section id="overview" className="hero">
          <div className="wrap">
            <img className="stack" src="./stack.svg" fetchPriority="high" alt="" width="760" height="580" />
            <div className="intro">
              <div className="overline"><i />Systems language · Native compiler</div>
              <h1>Beyond faster inference.<br /><span>Toward less inference.</span></h1>
              <p>Axi compiles typed programs to native Linux x86-64 code. Its compiler checks memory access, records what each function depends on and reuses optimizations found by Evolve.</p>
              <div className="actions">
                <a className="button primary" href="#architecture">Explore Axi <ArrowDown /></a>
                <a className="button" href={repository + '/blob/master/guide/DESIGN.md'} target="_blank" rel="noreferrer"><BookOpen /> Design guide <ArrowUpRight /></a>
              </div>
            </div>
          </div>
        </section>
        <Architecture />
        <Migration />
        <Research />
      </main>
      <footer>
        <div className="wrap">
          <Brand />
          <span>Experimental systems language</span>
          <a href="#overview">Back to top <ArrowUp size={16} /></a>
        </div>
      </footer>
    </>
  )
}

createRoot(document.getElementById('root')!).render(<App />)
