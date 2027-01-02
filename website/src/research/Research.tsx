import { useState } from 'react'
import { ArrowUpRight, Check, X } from 'lucide-react'
import { repository } from '../components/Navigation'
import { Retrofit } from './Retrofit'
import './research.css'

const priorities = [
  ['01–03', 'Language, correctness and isolation', 'The compiler already checks types, bounds and access through read-only views. The next steps are ownership across calls, clearer rules for external functions and a common syntax for array maps and structured programs.'],
  ['04–08', 'Measurement against optimized C', 'Check the same inputs, writes and error paths before timing. Measure execution, compilation and memory separately. A real port will also need recorded AI token use and peak context.'],
  ['09', 'AIM and reusable evidence', 'AIM describes dependencies, implementation choices and measured costs. The plan is to use dependency identities for incremental builds and to reuse passing unit tests when their inputs and dependencies are unchanged.'],
  ['10', 'Portability and the Base trial', 'C23 is the capability checklist. Once Axi can express a complete operation from Base, port it and run its original tests. Record missing features, authoring effort and runtime separately.'],
  ['11–14', 'Evolve and optimization history', 'Evolve already generates probe sequences and reuses checked rules across programs. Future searches should distinguish workloads with different winners and make it easy to restore an earlier verified choice.'],
]

const independent = [
  ['15–17', 'Model integration and retrofit', 'The Qwen experiments below test whether an existing model can skip work. Further work needs a defined quality budget and measurements of memory, latency and model size.'],
  ['18', 'Hardware and the KEU', 'A proposed Knowledge Execution Unit could run a stable operation on an FPGA. A physical implementation still needs checks against software and measurements of transfer cost, area, energy and latency.'],
]

function Plan({ title, path, topics }: { title: string, path: string, topics: string[][] }) {
  return <div className="plan">
    <h3><a href={repository + '/blob/master/guide/' + path} target="_blank" rel="noreferrer">{title} <ArrowUpRight size={17} /></a></h3>
    {topics.map(([range, topic, description]) => <details key={range}>
      <summary><span className="mono">{range}</span>{topic}</summary>
      <p>{description}</p>
      {range === '15–17' && <Retrofit />}
    </details>)}
  </div>
}

function EligibilityExample() {
  const [length, setLength] = useState(9)
  const remainder = length % 8

  return <article className="experiment">
    <span className="mono">Compiler example</span>
    <h3>Which implementation fits?</h3>
    <p>One Axi implementation adds two arrays eight elements at a time. It requires a known length with no remainder.</p>
    <div className="length" role="group" aria-label="Array length">
      Array length
      {[8, 9, 16].map(n => <button key={n} aria-pressed={n === length} onClick={() => setLength(n)}>{n}</button>)}
    </div>
    <div className="cells" aria-hidden="true">
      {Array.from({ length: 16 }, (_, i) =>
        <i key={i} className={i >= length ? '' : i < length - remainder ? 'used' : 'extra'} />
      )}
    </div>
    <div aria-live="polite" className={remainder ? 'result warning' : 'result'}>
      {remainder ? <X size={18} /> : <Check size={18} />}
      {remainder ? 'Ineligible. One element would be skipped.' : 'Eligible. Every element fits a complete group.'}
    </div>
  </article>
}

export function Research() {
  return <section id="research" className="section">
    <div className="wrap">
      <div className="section-title">
        <h2>Development roadmap</h2>
        <a className="inline-link" href={repository + '/blob/master/guide/DESIGN.md#one-design-across-all-18-considerations'} target="_blank" rel="noreferrer">All 18 design considerations <ArrowUpRight /></a>
      </div>
      <div className="research-layout">
        <div>
          <Plan title="Current focus · Language and compiler" path="TODO.md" topics={priorities} />
          <Plan title="Deferred · Independent research" path="TODO-RESEARCH.md" topics={independent} />
        </div>
        <div>
          <div className="milestone">
            <span className="mono">Next milestone</span>
            <h3>From commands to application modules</h3>
            <p>Axi can already build standalone tools that index text and count line feeds. Larger ports need ownership transfer between functions, stable interfaces across files and a small standard library.</p>
            <a className="inline-link" href={repository + '/blob/master/guide/TODO.md#c23-capability-checklist'} target="_blank" rel="noreferrer">C23 capability checklist <ArrowUpRight /></a>
          </div>
          <EligibilityExample />
        </div>
      </div>
    </div>
  </section>
}
