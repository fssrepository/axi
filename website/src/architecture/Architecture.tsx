import { useState, type CSSProperties } from 'react'
import { ArrowRight, ArrowUpRight } from 'lucide-react'
import { repository } from '../components/Navigation'
import { components } from './components'
import './architecture.css'

export function Architecture() {
  const [active, setActive] = useState(components[0])
  return <section id="architecture" className="section">
    <div className="wrap">
      <div className="section-title">
        <h2>Language and compiler</h2>
        <a className="inline-link" href={repository + '/blob/master/compiler/PROGRAMS.md'} target="_blank" rel="noreferrer">Language reference <ArrowUpRight /></a>
      </div>
      <div className="components" role="group" aria-label="System components">
        {components.map(item => (
          <button key={item.name} style={{'--tone': item.color} as CSSProperties}
            aria-pressed={item === active} aria-controls="component-detail" onClick={() => setActive(item)}>
            <item.icon className="glyph" aria-hidden="true" />
            <ArrowUpRight className="corner" aria-hidden="true" />
            <strong>{item.name}</strong>
            <span>{item.label}</span>
          </button>
        ))}
      </div>
      <div id="component-detail" aria-live="polite" style={{'--tone': active.color} as CSSProperties}>
        <div>
          <div className="mono">{active.name} / {active.label}</div>
          <h3>{active.title}</h3>
          <p>{active.text}</p>
          <a className="inline-link" href={repository + '/blob/master/' + active.path} target="_blank" rel="noreferrer">{active.link} <ArrowUpRight /></a>
        </div>
        {active.demo ? <active.demo /> : <div className="flow">
          <div>{active.stages.map((step, index) => <span key={step}>{index > 0 && <ArrowRight size={17} />}{step}</span>)}</div>
          <p>{active.example}</p>
        </div>}
      </div>
    </div>
  </section>
}
