import { useEffect, useState } from 'react'
import { ArrowUpRight, Menu, X } from 'lucide-react'

export const repository = 'https://github.com/fssrepository/axi'
const sections = ['Overview', 'Architecture', 'Migration', 'Research']

export function Brand() {
  return <a className="brand" href="#overview"><img src="./axi.svg" width="36" height="32" alt="" />Axi</a>
}

export function Navigation() {
  const [active, setActive] = useState('Overview')
  const [open, setOpen] = useState(false)
  useEffect(() => {
    const elements = sections.map(name => document.getElementById(name.toLowerCase())!)
    function update() {
      const atBottom = window.scrollY + window.innerHeight >= document.documentElement.scrollHeight - 2
      const current = atBottom ? sections.length : elements.filter(el => el.getBoundingClientRect().top <= 130).length
      setActive(sections[Math.max(0, current - 1)])
    }
    const requested = elements.find(el => '#' + el.id === location.hash)
    if (requested && !window.scrollY) requested.scrollIntoView({ behavior: 'instant' })
    update()
    window.addEventListener('scroll', update, { passive: true })
    return () => window.removeEventListener('scroll', update)
  }, [])

  return <header onKeyDown={e => {
    if (e.key === 'Escape' && open) {
      setOpen(false)
      document.getElementById('menu')?.focus()
    }
  }}>
    <div className="wrap" onClick={e => {
      if ((e.target as Element).closest('a')) setOpen(false)
    }}>
      <Brand />
      <button id="menu" aria-label="Navigation" aria-expanded={open} aria-controls="sections" onClick={() => setOpen(!open)}>
        {open ? <X /> : <Menu />}
      </button>
      <nav id="sections" className={open ? 'open' : ''}>
        {sections.map(name => <a key={name} href={'#' + name.toLowerCase()} aria-current={active === name ? 'location' : undefined}>{name === 'Research' ? 'Roadmap' : name}</a>)}
      </nav>
      <a className="button github" href={repository} target="_blank" rel="noreferrer">
        <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
          <path d="M12 .5a12 12 0 0 0-3.8 23.4c.6.1.82-.26.82-.58v-2.24c-3.34.72-4.04-1.42-4.04-1.42-.55-1.4-1.34-1.77-1.34-1.77-1.1-.75.08-.74.08-.74 1.21.09 1.85 1.25 1.85 1.25 1.07 1.85 2.82 1.32 3.51 1.01.11-.78.42-1.32.76-1.62-2.66-.3-5.46-1.33-5.46-5.94 0-1.31.47-2.39 1.24-3.23-.13-.3-.54-1.53.12-3.19 0 0 1.01-.32 3.3 1.23a11.5 11.5 0 0 1 6 0c2.29-1.55 3.3-1.23 3.3-1.23.66 1.66.25 2.89.12 3.19.77.84 1.24 1.92 1.24 3.23 0 4.62-2.8 5.63-5.48 5.93.43.38.81 1.11.81 2.24v3.3c0 .32.22.69.83.58A12 12 0 0 0 12 .5Z" />
        </svg>
        GitHub <ArrowUpRight />
      </a>
    </div>
    {open && <button className="scrim" aria-label="Close menu" onClick={() => setOpen(false)} />}
  </header>
}
