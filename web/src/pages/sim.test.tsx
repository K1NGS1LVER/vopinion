import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { MemoryRouter } from 'react-router-dom'
import { SimPage } from './sim'
import { installFetch, json } from '@/test/harness'

function mount() {
  return render(<MemoryRouter><SimPage /></MemoryRouter>)
}

function simState(running: boolean, tick: number) {
  return { Running: running, Speed: 1, Tick: tick, RNGSeed: 42 }
}

function usage() {
  return {
    rows: [{ key: 'groq/gpt-oss', in: 1200, out: 400, calls: 3, hits: 0 }],
    in: 1200,
    out: 400,
    calls: 3,
  }
}

describe('SimPage', () => {
  it('shows engine state and token usage', async () => {
    installFetch({
      'GET /api/sim': () => json(simState(true, 5)),
      'GET /api/sim/usage': () => json(usage()),
    })
    mount()
    expect(await screen.findByText('running')).toBeInTheDocument()
    expect(screen.getByText('tick 5')).toBeInTheDocument()
    expect(screen.getByText('seed 42')).toBeInTheDocument()
    expect(await screen.findByText('groq/gpt-oss')).toBeInTheDocument()
    expect(screen.getByText(/1.2K in/)).toBeInTheDocument()
  })

  it('pauses, resumes, and steps the engine', async () => {
    const user = userEvent.setup()
    let running = true
    let tick = 5
    installFetch({
      'GET /api/sim': () => json(simState(running, tick)),
      'GET /api/sim/usage': () => json(usage()),
      'POST /sim/pause': () => { running = false; return json({}) },
      'POST /sim/resume': () => { running = true; return json({}) },
      'POST /sim/step': () => { tick += 1; return json({}) },
    })
    mount()
    await screen.findByText('running')
    await user.click(screen.getByRole('button', { name: 'Pause' }))
    await screen.findByRole('button', { name: 'Resume' })
    await user.click(screen.getByRole('button', { name: 'Resume' }))
    await screen.findByRole('button', { name: 'Pause' })
    await user.click(screen.getByRole('button', { name: 'Step +1' }))
    await waitFor(() => expect(screen.getByText('tick 6')).toBeInTheDocument())
  })

  it('shows an empty usage message', async () => {
    installFetch({
      'GET /api/sim': () => json(simState(false, 0)),
      'GET /api/sim/usage': () => json({ rows: [], in: 0, out: 0, calls: 0 }),
    })
    mount()
    expect(await screen.findByText('No usage recorded today.')).toBeInTheDocument()
    expect(screen.getByText('paused')).toBeInTheDocument()
  })
})
