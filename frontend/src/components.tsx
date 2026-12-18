import { Check, ChevronDown, CircleHelp, X } from 'lucide-react'
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { plainKey } from './platform'
import { nf } from './stats'

export function Mark({ size = 36 }: { size?: number }) {
  return (
    <svg aria-hidden="true" width={size} height={size} viewBox="0 0 40 40" fill="none">
      <path d="M20 11V6" stroke="var(--brand)" strokeWidth="3" />
      <rect x="17" y="2" width="6" height="6" rx="2" fill="#ffac75" />
      <rect x="1" y="18" width="38" height="12" rx="4" fill="#8471e9" />
      <rect x="4" y="10" width="32" height="25" rx="9" fill="var(--brand)" />
      <rect x="7" y="14" width="26" height="17" rx="6" fill="#222043" />
      <path d="M14 20V25M25 20V25" stroke="#86f5fb" strokeWidth="3.7" strokeLinecap="round" />
    </svg>
  )
}
export function Count({ n }: { n: number }) {
  const ref = useRef<HTMLSpanElement>(null)
  const last = useRef(n)
  useLayoutEffect(() => {
    const el = ref.current!,
      initial = last.current
    last.current = n
    if (
      initial === n ||
      window.matchMedia('(prefers-reduced-motion: reduce)').matches ||
      document.documentElement.dataset.motion === 'off' ||
      document.documentElement.dataset.input === 'keys'
    ) {
      el.textContent = nf(n)
      return
    }
    let raf = 0
    const begin = performance.now()
    const frame = (at: number) => {
      const fraction = Math.min(1, Math.max(0, (at - begin) / 280))
      el.textContent = nf(initial + (n - initial) * (1 - (1 - fraction) ** 4))
      if (fraction < 1) raf = requestAnimationFrame(frame)
    }
    raf = requestAnimationFrame(frame)
    return () => {
      cancelAnimationFrame(raf)
      el.textContent = nf(n)
    }
  }, [n])
  return (
    <span className="num" ref={ref}>
      {nf(n)}
    </span>
  )
}
export function Floating({
  x,
  y,
  children,
  tipClass = '',
}: {
  x: number
  y: number
  children: ReactNode
  tipClass?: string
}) {
  const r = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    if (!r.current) return
    const el = r.current
    el.style.left = Math.max(8, Math.min(innerWidth - el.offsetWidth - 10, x - el.offsetWidth / 2)) + 'px'
    el.style.top = (y - el.offsetHeight - 15 < 8 ? y + 24 : y - el.offsetHeight - 15) + 'px'
  })
  return createPortal(
    <div role="tooltip" className={'float ' + tipClass} ref={r}>
      {children}
    </div>,
    document.body,
  )
}
export function Info({ text }: { text: string }) {
  const [p, set] = useState<{ x: number; y: number } | null>(null)
  const open = (el: HTMLElement) => {
    const r = el.getBoundingClientRect()
    set({ x: r.left + 8, y: r.top })
  }
  return (
    <button
      aria-label={text}
      className="info"
      onPointerEnter={(e) => open(e.currentTarget)}
      onFocus={(e) => open(e.currentTarget)}
      onPointerLeave={() => set(null)}
      onBlur={() => set(null)}
      onKeyDown={(e) => {
        if (e.key === 'Escape') set(null)
      }}
    >
      <CircleHelp size={14} />
      {p && <Floating {...p}>{text}</Floating>}
    </button>
  )
}
export type Choice = { value: string; label: string; icon?: ReactNode }
export function Menu({
  label,
  items,
  value,
  change,
  leading,
  compact = false,
  iconOnly = false,
  disabled = false,
  align = 'right',
  title,
}: {
  label: string
  items: Choice[]
  value?: string
  change: (v: string) => void
  leading?: ReactNode
  compact?: boolean
  iconOnly?: boolean
  disabled?: boolean
  align?: 'right' | 'left'
  title?: string
}) {
  const [open, set] = useState(false)
  const host = useRef<HTMLDivElement>(null),
    button = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    if (disabled) set(false)
  }, [disabled])
  useLayoutEffect(() => {
    if (!open || !host.current) return
    const box = host.current.getBoundingClientRect()
    const pop = host.current.querySelector<HTMLElement>('.pop')
    if (!pop) return
    const below = innerHeight - box.bottom - 18,
      above = box.top - 18
    const up = below < pop.offsetHeight && above > below
    pop.classList.toggle('up', up)
    pop.style.maxHeight = Math.min(320, Math.max(86, up ? above : below)) + 'px'
  }, [open])
  useEffect(() => {
    if (!open) return
    const outside = (e: Event) => {
      if (!host.current?.contains(e.target as Node)) set(false)
    }
    const key = (e: KeyboardEvent) => {
      if (!plainKey(e) || e.isComposing) return
      if (e.key === 'Escape') {
        set(false)
        button.current?.focus()
      }
      if (['ArrowDown', 'ArrowUp'].includes(e.key)) {
        const all = Array.from(host.current!.querySelectorAll('button[role=menuitem]')) as HTMLButtonElement[]
        const i = all.indexOf(document.activeElement as HTMLButtonElement)
        all[(i + (e.key === 'ArrowDown' ? 1 : -1) + all.length) % all.length]?.focus()
        e.preventDefault()
      }
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('focusin', outside)
    document.addEventListener('keydown', key)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('focusin', outside)
      document.removeEventListener('keydown', key)
    }
  }, [open])
  return (
    <div ref={host} className="menu">
      <button
        ref={button}
        disabled={disabled}
        aria-label={title || label}
        title={iconOnly ? title || label : undefined}
        aria-expanded={open}
        aria-haspopup="menu"
        className={'btn ' + (compact ? 'small ' : '') + (iconOnly ? 'square ' : '') + (open ? ' pressed' : '')}
        onClick={() => set(!open)}
      >
        {leading}
        {!iconOnly && (
          <>
            <span>{label}</span>
            <ChevronDown size={14} />
          </>
        )}
      </button>
      {open && (
        <div className={'pop ' + align} role="menu">
          {items.map((i) => (
            <button
              key={i.value}
              role="menuitem"
              className={i.value === value ? 'chosen' : ''}
              onClick={() => {
                set(false)
                button.current?.focus()
                change(i.value)
              }}
            >
              {i.icon}
              <span title={i.label}>{i.label}</span>
              {i.value === value && <Check size={15} />}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
export function Seg({
  options,
  value,
  onChange,
  label,
}: {
  options: Record<string, string>
  value: string
  onChange: (v: string) => void
  label: string
}) {
  return (
    <div role="group" aria-label={label} className="seg">
      {Object.entries(options).map(([k, l]) => (
        <button key={k} aria-pressed={k === value} onClick={() => onChange(k)}>
          {l}
        </button>
      ))}
    </div>
  )
}
export function Dialog({ title, close, children }: { title: string; close: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const dlg = ref.current!
    dlg.showModal()
    return () => dlg.close()
  }, [])
  return (
    <dialog
      ref={ref}
      aria-label={title}
      onCancel={close}
      onClick={(e) => {
        if (e.target === ref.current) close()
      }}
    >
      <section>
        <div className="between">
          <h2>{title}</h2>
          <button className="icon" aria-label="关闭" onClick={close}>
            <X size={19} />
          </button>
        </div>
        {children}
      </section>
    </dialog>
  )
}
export function Panel({
  title,
  action,
  children,
  extra = '',
  help,
}: {
  title: string
  action?: ReactNode
  children: ReactNode
  extra?: string
  help?: string
}) {
  return (
    <section className={'panel ' + extra}>
      <div className="between panelHead">
        <h2>
          {title}
          {help && <Info text={help} />}
        </h2>
        {action}
      </div>
      {children}
    </section>
  )
}
export const palette = [
  'var(--primary)',
  'var(--mint)',
  'var(--orange)',
  'var(--blue)',
  'var(--rose)',
  'var(--other)',
]
export function Dot({ color }: { color: string }) {
  return <span style={{ '--dot': color } as CSSProperties} className="dot" />
}
export function Empty({ children }: { children: ReactNode }) {
  return <div className="empty">{children}</div>
}
