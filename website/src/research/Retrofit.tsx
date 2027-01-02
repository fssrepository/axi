import { useState } from 'react'
import { ArrowRight } from 'lucide-react'
import { Ranking } from '../architecture/Evidence'
import evidence from '../../../experiments/retrofit/examples/gate/evolve/gate.result.json'
import delta from '../../../experiments/retrofit/examples/delta/report.json'
import prefill from '../../../experiments/retrofit/examples/prefill/prefill.region.json'

const ports = [187, 188, 193, 195]
const nodes = prefill.graph.nodes

function Dependencies() {
  const [port, setPort] = useState(188)
  const consumers = nodes.flatMap((node, i) => node.inputs.includes(port) ? [i + 2] : [])

  return <div className="evidence">
    <label>Qwen · Last decoder layer
      <select value={port} onChange={event => setPort(Number(event.target.value))}>
        {ports.map(id => <option key={id} value={id}>{id} · {nodes[id - 2].op}</option>)}
      </select>
    </label>
    <div className="consumers" aria-live="polite">
      <code>Port {port}</code><ArrowRight size={18} />
      <div>{consumers.map(id => <code key={id}>{id} · {nodes[id - 2].op}</code>)}</div>
    </div>
    <p>{port === 195 ? 'For an exact repeat, Axi saved this row and ran only the output projection. A changed token restored all 24 layers.' : 'Every consumer needs the value. A replacement must preserve each outgoing connection.'}</p>
  </div>
}

function Rewrite() {
  const [state, setState] = useState('empty')
  const valid = state === 'empty'
  return <div className="evidence">
    <label>Qwen · Linear attention
      <select value={state} onChange={event => setState(event.target.value)}>
        <option value="empty">First chunk · No state requested</option>
        <option value="prior">Continuing an earlier sequence</option>
        <option value="output">Another operation needs the final state</option>
      </select>
    </label>
    <div aria-live="polite">
      <div className="scores">
        <code className="winner">{valid ? 'Matrix × 0 = 0' : 'Keep original graph'}</code>
      </div>
      <p>{valid
        ? `Across ${delta.layers} layers, Axi removed two matrix products and one triangular solve per layer. All scores matched on ${delta.distinct_sequences} different inputs.`
        : state === 'prior'
          ? 'The previous state may carry information. Axi cannot assume that multiplying by it gives zero.'
          : 'This rule covers the attention output alone. A request for recurrent state falls outside its contract.'}</p>
    </div>
  </div>
}

export function Retrofit() {
  const [demo, setDemo] = useState('Gate')
  return <div className="retrofit">
    <div className="runs" role="group" aria-label="Qwen experiment">
      {['Gate', 'Dependencies', 'Zero state'].map(name =>
        <button key={name} aria-pressed={name === demo} onClick={() => setDemo(name)}>{name}</button>)}
    </div>
    {demo === 'Gate' ? <>
      <p>One greedy digit, projected from ten accepted additions. A fitted gate skipped {evidence.skipped_layers_per_exit} layers. A direct operator check matched its decisions on all {evidence.checked} expressions. The weights stayed unchanged.</p>
      <Ranking originalSeconds={evidence.median_ns.original / 1e9} optimizedSeconds={evidence.median_ns.direct / 1e9}
        setup={evidence.decision.projected.fixed_ns / 1e9} />
    </> : demo === 'Dependencies' ? <Dependencies /> : <Rewrite />}
  </div>
}
