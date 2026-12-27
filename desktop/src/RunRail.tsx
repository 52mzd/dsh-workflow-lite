import { useEffect, useRef } from 'react'
import { type Run, live, labels } from './model'
import { Agent } from './ui'
import { motion, Streaks, SwapText } from './workflow/motion'

// Layout is bound to this run's immutable plan, independently of subsequent canvas edits.
function status(run: Run, index: number) {
  if (run.outputs[index]?.ended) return ['done', '已返回']
  if (index > run.index) return ['pending', '未执行']
  if (run.status === 'waiting') return ['waiting', '待确认']
  if (live(run)) return ['running', '执行中']
  return [run.status === 'failed' ? 'failed' : 'skipped', labels[run.status]]
}
export function RunRail({ run }: { run: Run }) {
  const focus = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    focus.current?.scrollIntoView({ block: 'nearest', inline: 'center' })
  }, [run.index])
  const stages = run.plan.stages
  const active = run.question?.kind === 'handoff' ? run.index + 1 : run.index
  const wires = stages.slice(1).map((_, index) => ({
    path: 'M' + (index * 206 + 154) + ' 46 H' + (index * 206 + 206),
    key: String(index),
    active: live(run) && index + 1 === active,
  }))
  return (
    <div className="railWindow">
      <div className="rail" style={{ width: stages.length * 206 - 52 }}>
        <svg width="100%" height="92" aria-hidden="true">
          {wires.map((w) => (
            <path
              key={w.key}
              d={w.path}
              stroke={w.active ? 'var(--accent)' : 'var(--edge)'}
              strokeWidth={2}
            />
          ))}
        </svg>
        <Streaks wires={wires} />
        {stages.map((step, i) => {
          const [state, text] = status(run, i)
          return (
            <button
              key={i}
              ref={i === active ? focus : undefined}
              className={motion.card + ' railNode'}
              data-run={state}
              style={{ left: 206 * i }}
              onClick={() =>
                document.getElementById('stage-' + i)?.scrollIntoView({
                  block: 'nearest',
                  behavior: matchMedia('(prefers-reduced-motion: reduce)').matches
                    ? 'instant'
                    : 'smooth',
                })
              }
            >
              <strong>{step.title}</strong>
              <Agent host={step.host} />
              <span className={motion.status + ' railStatus'} data-status={state}>
                <SwapText text={text} />
              </span>
            </button>
          )
        })}
      </div>
    </div>
  )
}
