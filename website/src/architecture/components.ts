import { Box, Layers, ShieldCheck, ArrowLeftRight, Orbit, Cpu } from 'lucide-react'

export const components = [
  {
    name: 'Axi', label: 'Language core', icon: Box, color: '#b59aff',
    title: 'Describe the operation once',
    text: 'Axi would capture what code does, which data it can touch and how it can run. The same description could guide a compiler, a translation tool or a hardware implementation.',
    stages: ['Typed inputs', 'Operation graph', 'Native code'],
    example: 'Two arrays of equal length go in. One array comes out. The original inputs must stay unchanged.',
  },
  {
    name: 'AIM', label: 'Metadata', icon: Layers, color: '#82aeff',
    title: 'Read the evidence behind a choice',
    text: 'Axi Intelligence Metadata would attach a compact record to each implementation. An AI could check guarantees, dependencies and measured costs without reopening the entire project.',
    stages: ['Implementation', 'Cost descriptor', 'Selection'],
    example: 'A timing from one processor may be irrelevant on another. Keep the correctness evidence and mark the new cost as unknown.',
  },
  {
    name: 'Proof', label: 'Verification', icon: ShieldCheck, color: '#66dabf',
    title: 'Check the contract before ranking candidates',
    text: 'Proof would verify types, storage boundaries and permitted effects. Each result would distinguish guarantees established by a checker from properties observed in tests.',
    stages: ['Contract', 'Check conditions', 'Accept or reject'],
    example: 'Reject an output buffer that overlaps either input. Even a very fast implementation must obey that rule.',
  },
  {
    name: 'Bridge', label: 'Migration', icon: ArrowLeftRight, color: '#ffb983',
    title: 'Connect languages through a shared representation',
    text: 'Bridge would import supported operations into Axi, preserve their contracts and emit readable code for another target. A semantic difference that cannot be represented should stop the translation.',
    stages: ['Source language', 'Axi contract', 'Target language'],
    example: 'An addition that wraps on overflow in Rust must still wrap in the generated code. Try the migration example below.',
  },
  {
    name: 'Evolve', label: 'Optimization', icon: Orbit, color: '#e696dc',
    title: 'Keep what worked and when it worked',
    text: 'Evolve would search for better implementations while building the knowledge base. Later builds could select a verified candidate and reuse its evidence without repeating the search.',
    stages: ['Generate variants', 'Test and measure', 'Store evidence'],
    example: 'A loop that processes eight elements at a time needs a way to handle the ninth. Save that limitation alongside its timing.',
  },
  {
    name: 'KEU', label: 'Hardware', icon: Cpu, color: '#76d8f6',
    title: 'Move verified work into hardware',
    text: 'A Knowledge Execution Unit could run a stable operation directly in a circuit. The research question is whether the work saved outweighs the cost of moving data and routing requests.',
    stages: ['Verified operation', 'Circuit mapping', 'Execution'],
    example: 'First check wrapping addition in software, then replay it on a circuit. A model could route matching inputs to that circuit and keep the neural path for uncertain cases.',
  },
]
