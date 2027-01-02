import { useState } from 'react'
import { ArrowUpRight } from 'lucide-react'
import { repository } from '../components/Navigation'
import counter from '../../../benchmarks/file_count/axi/counter.axi?raw'
import blocks from '../../../benchmarks/line_index/axi/blocks.axi?raw'
import filterProgram from '../../../benchmarks/filter/axi/filter.axi?raw'
import cli from '../../../benchmarks/line_index/axi/cli.axi?raw'
import index from '../../../benchmarks/line_index/axi/index.axi?raw'
import ledger from '../../../benchmarks/ledger/axi/ledger.axi?raw'
import runs from '../../../benchmarks/runs/axi/runs.axi?raw'
import predicates from '../../../benchmarks/runs/axi/predicates.axi?raw'
import sort from '../../../benchmarks/record_sort/axi/sort.axi?raw'
import records from '../../../benchmarks/record_sort/axi/records.axi?raw'
import unsigned from '../../../benchmarks/squared_difference/axi/u32.axi?raw'
import floating from '../../../benchmarks/squared_difference/axi/f32.axi?raw'
import metrics from '../../../benchmarks/squared_difference/axi/metrics.axi?raw'
import squares from '../../../benchmarks/squared_difference/axi/squares.axi?raw'

const sources = { runs, predicates, ledger, sort, records, filter: filterProgram, counter, cli, blocks, index, u32: unsigned, f32: floating, metrics, squares }
type FileName = keyof typeof sources
const files = Object.keys(sources) as FileName[]

export function Language() {
  const [file, setFile] = useState<FileName>('runs')
  return <div className="evidence">
    <div className="runs" role="group" aria-label="Source file">
      {files.map(name => <button key={name} aria-pressed={file === name}
        onClick={() => setFile(name)}>{name}.axi</button>)}
    </div>
    <div aria-live="polite">
      <pre>{sources[file].trim()}</pre>
      <p>{file === 'runs' ? 'For [5, 6, 1, 7, 8] at threshold 5, two runs tie. The earlier one wins. Only the result slice allows writes.'
        : file === 'predicates' ? 'Equality counts. Changing this comparison also changes the caller’s results.'
        : file === 'ledger' ? 'Totals embeds a pair of balances. A callback receives a copy of the full record and returns the state for the next entry.'
        : file === 'sort' ? 'Only greater keys move to the right. Equal keys keep their original order, and each assignment copies the complete row.'
        : file === 'filter' ? 'Above the threshold, each sample widens to 64 bits. The compiler can combine partial sums when it can establish that every addition in the group is exact.'
        : file === 'counter' ? 'The file owner releases its handle on early returns. The newlines helper counts at most one match per byte.'
        : file === 'blocks' ? 'Each block returns a new cursor. A line can cross a block boundary without copying the entire line.'
        : file === 'cli' ? 'The command reads into an owned buffer. The view text[:used] passes only the bytes read so far. Open blocks.axi to see how it finds the lines.'
        : file === 'index' ? 'A blank line counts. A final newline adds no extra line. The index grows on demand and writes the result only after the last allocation succeeds.'
        : file === 'records' ? 'The helper reads a slice of 16-byte rows. It can inspect keys but cannot change a record.'
        : file === 'squares' ? 'Each exported function multiplies its input by itself.'
        : file === 'metrics' ? 'Both functions subtract first, then call the matching square function.'
          : 'This map calls a function in metrics.axi. Open that file to follow the call.'}</p>
    </div>
  </div>
}

export function Dependencies() {
  const [port, setPort] = useState(-1)
  const [edit, setEdit] = useState('body')
  return <div className="evidence">
    <label>Squared difference · Inspect
      <select value={port} onChange={event => setPort(Number(event.target.value))}>
        <option value="-1">Module edit · square_u32</option>
        <option value="0">0 · Observed</option>
        <option value="1">1 · Expected</option>
        <option value="2">2 · Difference</option>
        <option value="3">3 · Squared difference</option>
      </select>
    </label>
    {port === -1 ? <>
      <div className="runs" role="group" aria-label="Change to square_u32">
        {['rename', 'body', 'signature'].map(name =>
          <button key={name} aria-pressed={edit === name} onClick={() => setEdit(name)}>
            {name === 'rename' ? 'Rename a local' : name === 'body' ? 'Edit arithmetic' : 'Add an argument'}
          </button>)}
      </div>
      <div aria-live="polite">
        <div className="scores">
          <code className="winner">u32 · {edit === 'rename' ? 'Unchanged' : edit === 'body' ? 'Rebuild' : 'Fix caller'}</code>
          <code>f32 · Unchanged</code>
        </div>
        <p>{edit === 'rename' ? 'Local variable names leave both the signature and the computation unchanged.'
          : edit === 'body' ? 'A new operation changes the code inlined into error_u32. Its caller still supplies the correct arguments.'
            : 'The old call in metrics.axi supplies one argument. The edited function requires two.'}</p>
      </div>
    </> : <div aria-live="polite">
      <div className="scores"><code className="winner">{port < 2 ? 'sub.wrap(0, 1)' : port === 2 ? 'mul.wrap(2, 2)' : 'Output array'}</code></div>
      <p>{port < 2 ? 'Subtraction reads both inputs. Swapping them changes the intermediate value.'
        : port === 2 ? 'The square function reads the difference twice. One register holds the value for both uses.'
          : 'Both functions finish at port 3. Only this result is written to memory.'}</p>
    </div>}
  </div>
}

export function Contract() {
  const [check, setCheck] = useState('slice')
  return <div className="evidence">
    <label>Access to check
      <select value={check} onChange={event => setCheck(event.target.value)}>
        <optgroup label="File counter">
          <option value="slice">Slice · data[:newlines(data)]</option>
          <option value="index">Index · data[newlines(data)]</option>
        </optgroup>
        <optgroup label="Squared difference · output buffer">
          <option value="valid">Separate · Enough space</option>
          <option value="short">One element too short</option>
          <option value="overlap">Overlaps an input</option>
        </optgroup>
      </select>
    </label>
    {check === 'slice' || check === 'index' ? <div aria-live="polite">
      <pre>0 ≤ newlines(data) ≤ len(data)</pre>
      <div className="scores"><code className="winner">{check === 'slice' ? 'Proven · Omit endpoint check' : 'Runtime · Keep index check'}</code></div>
      <p>{check === 'slice' ? 'A slice can end exactly at the input length. The caller can reuse the bound derived from counter.axi.'
        : 'If all three bytes are line feeds, the count is 3. The last valid index is 2. The compiler keeps the check.'}</p>
    </div> : <div aria-live="polite">
      <div className="scores"><code className="winner">{check === 'valid' ? 'Write [1, 36]' : 'Reject before writing'}</code></div>
      <p>{check === 'valid' ? 'For [0, 3] and [1, 9], unsigned subtraction wraps. Squaring the differences gives 1 and 36.'
        : check === 'short' ? 'The map needs two output elements. The available slot remains untouched.'
          : 'The inputs can share storage. The output must be disjoint from both.'}</p>
    </div>}
  </div>
}

const streams = [
  { label: 'Blank line', input: 'one\\n\\nthree', output: '0\n4\n5', note: 'The blank line starts at byte 4. The next line starts one byte later.' },
  { label: 'Final newline', input: 'one\\ntwo\\n', output: '0\n4', note: 'The final newline ends the last line. It creates no extra offset.' },
  { label: 'Invalid input', input: 'one\\n\\0two', output: '', note: 'A NUL byte invalidates the whole input. The command exits with status 1 before printing any offsets.' },
]

export function Native() {
  const [sample, setSample] = useState(streams[0])
  return <div className="evidence">
    <div className="runs" role="group" aria-label="Example input">
      {streams.map(item => <button key={item.label} aria-pressed={sample === item}
        onClick={() => setSample(item)}>{item.label}</button>)}
    </div>
    <div aria-live="polite">
      <pre className="terminal"><span>$</span> axic -o offsets axi/cli.axi{'\n'}<span>$</span> printf '{sample.input}' | ./offsets{'\n'}{sample.output}</pre>
      <p>{sample.note}</p>
    </div>
  </div>
}

export function Ranking({ originalSeconds = 20, optimizedSeconds = 16, setup = 6 } = {}) {
  const [runs, setRuns] = useState(1000)
  const original = originalSeconds * runs
  const optimized = setup + optimizedSeconds * runs
  const seconds = (n: number) => n.toLocaleString('en-US', { maximumFractionDigits: 2 }) + ' s'
  const first = Math.floor(setup / (originalSeconds - optimizedSeconds)) + 1

  return <div className="evidence">
    <div className="runs" role="group" aria-label="Expected runs">
      <span>Runs</span>
      {Array.from(new Set([1, 2, 10, first - 1, first, 1000])).sort((a, b) => a - b).map(n => <button key={n} aria-pressed={n === runs}
        onClick={() => setRuns(n)}>{n.toLocaleString('en-US')}</button>)}
    </div>
    <div aria-live="polite">
      <div className="scores">
        <code className={original <= optimized ? 'winner' : ''}>Original · {seconds(original)}</code>
        <code className={optimized < original ? 'winner' : ''}>Optimized · {seconds(optimized)}</code>
      </div>
      <p>{optimized < original ? `Save ${seconds(original - optimized)}.` : `The original saves ${seconds(optimized - original)}.`} Setup costs {seconds(setup)} once. Savings begin at run {first}.</p>
    </div>
  </div>
}


const comparisons = {
  'Longest run': { path: 'runs', times: [4.056167, 0.062932, 0.069661], sample: 'Mixed inputs · 1,024 elements · x86-64 · GCC 15.2', detail: 'For x86-64, Evolve chose to check runs of length 1, 2, 6, 12, 24 and 32. The sixth finalist passed both replays across all five input patterns. On five additional mixed datasets, Axi used a median of 9.3% less time on x86-64 and 3.8% less on AVX2 than the fastest C23 control. C won some individual comparisons.' },
  'File counter': { path: 'file_count', times: [0.0649, 0.0493, 0.0532], sample: 'Warm 1 MiB file · C23 · GCC 15.2', detail: 'The first search missed the C target. After 128 variants, the saved choice used 7.4% less time per byte than the fastest C median. The measurement includes opening, reading and closing the file.' },
  'Stable sort': { path: 'record_sort', times: [13.369204, 1.560310, 1.886937], sample: '64 records · 32 possible keys · C23 · GCC 15.2', detail: 'Evolve selected stable counting sort for this narrow key range. All 45 variants passed 3,380 cases. The selected median was 17.3% below the fastest of four C23 controls. Wider keys can trigger insertion sort.' },
  'Histogram': { path: 'histogram', times: [0.819532, 0.339785, 0.342373], sample: '4,096 bytes · four input patterns · C23 · GCC 15.2', detail: 'Evolve split one counter table into four and merged the totals. Each of nine variants passed 16,388 cases. The selected median was 58.5% below direct Axi and 0.8% below the fastest C23 control. Timing ranges overlap.' },
  'Filter': { path: 'filter', times: [3.325049, 0.090104, 0.092095], sample: '4,096 samples · C23 · GCC 15.2', detail: 'All 24 AVX2 variants passed 52,872 checks each. The selected median was 2.2% lower than the fastest of five C versions. Their ranges overlap and the order reversed in another run.' },
  'Unsigned distance': { path: 'abs_diff_u32', times: [0.23662, 0.15015, 0.16228], sample: '1,024 elements · C17 · GCC 11.4', detail: 'The selected code reuses one subtraction. It took 7.5% less time than C on this workload.' },
}
type Workload = keyof typeof comparisons

export function Evolution() {
  const [workload, setWorkload] = useState<Workload>('Longest run')
  const { path, times, detail, sample } = comparisons[workload]
  return <div className="evidence">
    <div className="runs" role="group" aria-label="Measured workload">
      {(Object.keys(comparisons) as Workload[]).map(name =>
        <button key={name} aria-pressed={name === workload} onClick={() => setWorkload(name)}>{name}</button>)}
    </div>
    <div className="timings" aria-live="polite">
      {times.map((time, index) => <div key={index}>
        <span>{[workload === 'Unsigned distance' ? 'Axi vector' : 'Axi direct', 'Axi selected', 'Optimized C'][index]}</span>
        <span>{time.toFixed(5)} ns</span>
        <i style={{width: time / Math.max(...times) * 100 + '%'}} />
      </div>)}
      <p>Median per {workload === 'File counter' ? 'byte' : workload === 'Stable sort' ? 'record' : 'element'} · {sample} · i5-1335U</p>
      <p>{detail}</p>
      <a className="inline-link" href={repository + '/blob/master/benchmarks/' + path + '/README.md'} target="_blank" rel="noreferrer">Method and results <ArrowUpRight /></a>
    </div>
    <details><summary>Illustration of one-time search cost</summary>
      <Ranking />
    </details>
  </div>
}
