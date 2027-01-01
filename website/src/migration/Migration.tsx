import { useState } from 'react'
import { ArrowDownUp, ChevronDown, ArrowRight, Check } from 'lucide-react'
import './migration.css'

// Hand-written equivalents of one scalar operation, not compiler output.
const snippets = {
  Rust: 'fn add(a: u32, b: u32) -> u32 {\n    a.wrapping_add(b)\n}',
  C: '#include <stdint.h>\n\nuint32_t add(uint32_t a, uint32_t b) {\n    return (uint32_t)((uint64_t)a + b);\n}',
  Zig: 'fn add(a: u32, b: u32) u32 {\n    return a +% b;\n}',
  Go: 'func add(a, b uint32) uint32 {\n    return a + b\n}',
}

type Language = keyof typeof snippets
const languages = Object.keys(snippets) as Language[]

function CodePane({ label, language, onSelect }: {
  label: string
  language: Language
  onSelect: (language: Language) => void
}) {
  return <div className="code-pane">
    <label>
      <span className="mono">{label}</span>
      <select value={language} onChange={event => onSelect(event.target.value as Language)}>
        {languages.map(lang => <option key={lang}>{lang}</option>)}
      </select>
      <ChevronDown size={16} />
    </label>
    <pre><code>{snippets[language]}</code></pre>
  </div>
}

export function Migration() {
  const [source, setSource] = useState<Language>('Rust')
  const [target, setTarget] = useState<Language>('C')
  function swap() {
    setSource(target)
    setTarget(source)
  }

  return <section id="migration" className="section">
    <div className="wrap">
      <div className="section-title">
        <h2>Language migration</h2>
        <span className="mono">Bridge / Concept example</span>
      </div>
      <p className="explanation">One adapter per language could replace a translator for every pair. Choose a source and target to see how Axi would preserve the same operation across languages.</p>
      <div className="bridge">
        <CodePane label="Source" language={source} onSelect={lang => lang === target ? swap() : setSource(lang)} />
        <div className="contract">
          <ArrowRight className="in" />
          <img src="./axi.svg" width="31" height="28" alt="" />
          <h3>Axi contract</h3>
          <code>u32 + u32 → u32</code>
          <span>Wrap on overflow</span>
          <ArrowRight className="out" />
        </div>
        <CodePane label="Target" language={target} onSelect={lang => lang === source ? swap() : setTarget(lang)} />
      </div>
      <div className="migration-caption">
        <div><Check size={18} /><span>Both examples return <strong>0</strong> when adding 1 to 4,294,967,295.</span></div>
        <button className="button" onClick={swap}><ArrowDownUp />Swap languages</button>
      </div>
      <p className="note">These hand-written examples illustrate the proposal. A translator would need to flag any behavior it could not preserve.</p>
    </div>
  </section>
}
