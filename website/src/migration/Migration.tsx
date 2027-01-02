import { useState } from 'react'
import { ArrowDownUp, ChevronDown, ArrowRight, Check, ArrowUpRight } from 'lucide-react'
import reference from '../../../benchmarks/runs/c/runs.c?raw'
import runs from '../../../benchmarks/runs/axi/runs.axi?raw'
import { repository } from '../components/Navigation'
import './migration.css'

// Hand-written equivalents of one scalar operation, not compiler output.
const snippets = {
  Axi: 'program addition\n\nfn add(a: u32, b: u32) -> u32 {\n    return a + b\n}',
  Rust: 'fn add(a: u32, b: u32) -> u32 {\n    a.wrapping_add(b)\n}',
  C: '#include <stdint.h>\n\nuint32_t add(uint32_t a, uint32_t b) {\n    return (uint32_t)((uint64_t)a + b);\n}',
  Zig: 'fn add(a: u32, b: u32) u32 {\n    return a +% b;\n}',
  Go: 'func add(a, b uint32) uint32 {\n    return a + b\n}',
}

type Language = keyof typeof snippets
const languages = Object.keys(snippets) as Language[]

const port = { C: reference.trim(), Axi: runs.trim() }
const values = [5, 6, 1, 7, 8]

function RunExample() {
  const [threshold, setThreshold] = useState(5)
  let current = 0, start = 0, count = 0
  values.forEach((value, i) => {
    current = value >= threshold ? current + 1 : 0
    if (current > count) {
      count = current
      start = i + 1 - count
    }
  })
  return <div className="run-example">
    <label>Threshold
      <input type="range" min="1" max="9" value={threshold}
        onChange={event => setThreshold(Number(event.target.value))} />
      <strong>{threshold}</strong>
    </label>
    <div className="sequence">{values.map((value, i) =>
      <span key={i} className={i >= start && i < start + count ? 'best' : ''}>{value}</span>)}</div>
    <output aria-live="polite">Start {start} · Length {count}</output>
  </div>
}

function CodePane({ label, language, onSelect, benchmark }: {
  label: string
  language: Language
  onSelect: (language: Language) => void
  benchmark: boolean
}) {
  return <div className="code-pane">
    <label>
      <span className="mono">{label}</span>
      <select value={language} onChange={event => onSelect(event.target.value as Language)}>
        {(benchmark ? Object.keys(port) : languages).map(lang =>
          <option key={lang} value={lang}>{benchmark && lang === 'C' ? 'C23' : lang}</option>)}
      </select>
      <ChevronDown size={16} />
    </label>
    <pre tabIndex={0}><code>{benchmark && (language === 'C' || language === 'Axi') ? port[language] : snippets[language]}</code></pre>
  </div>
}

export function Migration() {
  const [benchmark, setBenchmark] = useState(true)
  const [source, setSource] = useState<Language>('C')
  const [target, setTarget] = useState<Language>('Axi')
  function swap() {
    setSource(target)
    setTarget(source)
  }
  function changeExample(next: boolean) {
    if (next === benchmark) return
    setBenchmark(next)
    setSource('C')
    setTarget('Axi')
  }

  return <section id="migration" className="section">
    <div className="wrap">
      <div className="section-title">
        <h2>Porting a program to Axi</h2>
        <div className="runs" role="group" aria-label="Porting example">
          <button aria-pressed={benchmark} onClick={() => changeExample(true)}>Longest run</button>
          <button aria-pressed={!benchmark} onClick={() => changeExample(false)}>Integer addition</button>
        </div>
      </div>
      <p className="explanation">{benchmark
        ? 'Both functions find the longest stretch of values at or above the threshold. On a tie, the first stretch wins. Move the threshold to see the expected result.'
        : 'An AI or developer can express the same arithmetic rule in several languages. Compare these hand-written examples of unsigned addition.'}</p>
      {benchmark && <RunExample />}
      <div className="bridge" key={String(benchmark)}>
        <CodePane benchmark={benchmark} label="Source" language={source} onSelect={lang => lang === target ? swap() : setSource(lang)} />
        <div className="contract">
          <ArrowRight className="in" />
          <img src="./axi.svg" width="31" height="28" alt="" />
          <h3>Shared contract</h3>
          <code>{benchmark ? '[start, length]' : 'u32 + u32 → u32'}</code>
          <span>{benchmark ? 'First run wins ties' : 'Wrap on overflow'}</span>
          <ArrowRight className="out" />
        </div>
        <CodePane benchmark={benchmark} label="Target" language={target} onSelect={lang => lang === source ? swap() : setTarget(lang)} />
      </div>
      <div className="migration-caption">
        <div><Check size={18} /><span>{benchmark
          ? <>C23 and Axi agreed on <strong>143,364 cases</strong>, including ties and short output buffers.</>
          : <>Both examples return <strong>0</strong> when adding 1 to 4,294,967,295.</>}</span></div>
        <button className="button" onClick={swap}><ArrowDownUp />Swap languages</button>
      </div>
      {benchmark ? <a className="inline-link" href={repository + '/tree/master/benchmarks/runs'} target="_blank" rel="noreferrer">Source files, predicate and C23 tests <ArrowUpRight /></a>
        : <p className="note">A complete port also needs checks for memory access, side effects and errors.</p>}
    </div>
  </section>
}
