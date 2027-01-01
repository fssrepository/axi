import { useState } from 'react'
import { ArrowUpRight, Check, X } from 'lucide-react'
import { repository } from '../components/Navigation'
import './research.css'

const questions = [
  ['01–06', 'How do we measure progress?', 'Measure execution, compilation, memory use, tokens and peak context on the same edit. Disqualify incorrect results before comparing costs.'],
  ['07–10', 'What should the compiler remember?', 'Store verified variants, translation rules and the conditions behind a measurement. A later build could choose a known implementation without running another search.'],
  ['11–16', 'Can the same evidence travel?', 'Test whether combining modules or moving code to a circuit changes the original assumptions. Track the history of each transformation so a faulty choice can be reversed.'],
  ['17–18', 'Could an existing network use less inference?', 'Test a learned gate on a pretrained model. Route a known input to a verified operation and keep the original neural path for uncertain cases. Measure routing overhead and check other capabilities.'],
]

function EligibilityExample() {
  const [length, setLength] = useState(9)
  const remainder = length % 8

  return <article className="experiment">
    <span className="mono">Proposed experiment</span>
    <h3>Which implementation fits?</h3>
    <p>Imagine adding two arrays eight elements at a time. This version can only process complete groups of eight.</p>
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
        <h2>Research questions</h2>
        <a className="inline-link" href={repository + '/blob/master/guide/TODO.md'} target="_blank" rel="noreferrer">All 18 design considerations <ArrowUpRight /></a>
      </div>
      <div className="research-layout">
        <div>
          <p>Axi is at the concept stage. Each proposal needs a test before we can claim a gain in speed, cost or reliability.</p>
          {questions.map(([range, question, answer]) => <details key={range}>
            <summary><span className="mono">{range}</span>{question}</summary>
            <p>{answer}</p>
          </details>)}
        </div>
        <EligibilityExample />
      </div>
    </div>
  </section>
}
