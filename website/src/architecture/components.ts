import { Contract, Dependencies, Language, Evolution, Native } from './Evidence'
import { Box, Layers, ShieldCheck, ArrowLeftRight, Orbit, Cpu } from 'lucide-react'

export const components = [
  {
    name: 'Axi', label: 'Language core', icon: Box, color: '#b59aff',
    title: 'What does an Axi program look like?',
    text: 'Start with runs.axi. It tracks the longest stretch of values at or above a threshold. The predicate lives in a separate file. Explore the other examples for records, callbacks, owned storage and array maps.',
    demo: Language, link: 'Browse the examples', path: 'guide/TODO.md#which-programs-should-drive-language-development',
  },
  {
    name: 'Proof', label: 'Verification', icon: ShieldCheck, color: '#66dabf',
    title: 'Which checks can the compiler prove?',
    text: 'The file counter counts each newline byte once. The compiler can prove the count never exceeds the input length and reuse that bound in a caller. Compare a slice endpoint with an array index to see why one still needs a check.',
    demo: Contract, link: 'Inspect the proof report', path: 'compiler/PROGRAMS.md#inspect-the-evidence',
  },
  {
    name: 'Native', label: 'Code generation', icon: Cpu, color: '#76d8f6',
    title: 'From source to a standalone command',
    text: 'On Linux x86-64, axic writes an ELF executable directly. The offsets command reads a stream in blocks of 4,096 bytes and prints the starting byte of each line. It needs no virtual machine or installed C runtime.',
    demo: Native, link: 'Build the offsets command', path: 'benchmarks/line_index/README.md',
  },
  {
    name: 'AIM', label: 'Metadata', icon: Layers, color: '#82aeff',
    title: 'Which callers does an edit affect?',
    text: 'AIM records function dependencies, memory access and the selected implementation. This example illustrates how an edit affects two callers. Incremental compilation and reuse of unit test results are planned.',
    demo: Dependencies, link: 'Follow a dependency', path: 'benchmarks/squared_difference/README.md',
  },
  {
    name: 'Evolve', label: 'Optimization', icon: Orbit, color: '#e696dc',
    title: 'Search once, reuse the result',
    text: 'Evolve generates and checks variants offline. It measures each eligible implementation against direct Axi and optimized C. A later build can replay a saved decision. Another program can reuse a matching rule after the compiler checks its assumptions.',
    demo: Evolution, link: 'See how programs share rules', path: 'evolve/README.md',
  },
  {
    name: 'Portability', label: 'AI-assisted ports', icon: ArrowLeftRight, color: '#ffb983',
    title: 'Can Axi express the original behavior?',
    text: 'C23 guides language coverage. An AI or developer writes the port and checks results, mutations and failures against the original. Eight working examples exercise specific contracts. Ownership transfer, foreign calls and atomics still need work.',
    stages: ['Source tests', 'Axi port', 'Same behavior'],
    example: 'A ledger passes a 24-byte record to a callback for each entry. The C23 and Axi versions agreed on totals, callback order and call counts across 2,050 cases.',
    link: 'Check the ledger port', path: 'benchmarks/ledger/README.md',
  },
]
