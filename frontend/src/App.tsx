import React, { useEffect, useState } from 'react'

type Msg = { from: string; text: string }

export default function App() {
  const [messages, setMessages] = useState<Msg[]>([])
  const [input, setInput] = useState('')
  const [model, setModel] = useState('unknown')

  useEffect(() => {
    fetch('/api/model').then(r => r.json()).then(d => setModel(d.model || 'unknown')).catch(()=>{})
  }, [])

  const send = async () => {
    if (!input) return
    const res = await fetch('/api/chat', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({ prompt: input }),
    })
    const js = await res.json()
    const id = js.id
    setMessages(prev => [...prev, { from: 'user', text: input }])
    setInput('')

    const es = new EventSource(`/api/stream/${id}`)
    let acc = ''
    es.onmessage = (ev) => {
      acc += ev.data
      setMessages(prev => {
        const others = prev.filter(m => m.from !== 'ai-draft')
        return [...others, { from: 'ai-draft', text: acc }]
      })
    }
    es.addEventListener('done', () => {
      setMessages(prev => prev.map(m => m.from === 'ai-draft' ? { from: 'ai', text: m.text } : m))
      es.close()
    })
    es.onerror = () => {
      es.close()
    }
  }

  return (
    <div style={{maxWidth:800, margin:'24px auto', fontFamily:'Arial, sans-serif'}}>
      <h2>CyberOps AI Chatbot — Model: {model}</h2>
      <div style={{border:'1px solid #ddd', padding:12, minHeight:240, background:'#fafafa'}}>
        {messages.length === 0 && <div style={{color:'#666'}}>No messages yet — send a prompt.</div>}
        {messages.map((m, i) => (
          <div key={i} style={{marginBottom:10}}>
            <b>{m.from}:</b> <span style={{whiteSpace:'pre-wrap'}}>{m.text}</span>
          </div>
        ))}
      </div>

      <div style={{display:'flex', marginTop:12}}>
        <input value={input} onChange={e => setInput(e.target.value)} style={{flex:1, padding:8}} placeholder="Enter prompt (e.g., 'Identify open ports on 10.0.0.0/24')"/>
        <button onClick={send} style={{marginLeft:8, padding:'8px 12px'}}>Send</button>
      </div>
    </div>
  )
}
