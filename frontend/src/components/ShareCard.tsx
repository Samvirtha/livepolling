import { useEffect, useState } from 'react'
import QRCode from 'qrcode'
import { API } from '../api/client'

interface Props {
  pollId: string
  large?: boolean
}

// ShareCard shows the public link, a QR code for phones, and a copy button.
export function ShareCard({ pollId, large }: Props) {
  const [qr, setQr] = useState('')
  const [copied, setCopied] = useState(false)
  const shareUrl = `${window.location.origin}/p/${pollId}`

  useEffect(() => {
    QRCode.toDataURL(shareUrl, {
      margin: 1,
      width: large ? 360 : 180,
      color: { dark: '#0d0f14', light: '#f4f1ea' },
    })
      .then(setQr)
      .catch(() => setQr(''))
  }, [shareUrl, large])

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(shareUrl)
    } catch {
      // clipboard permission denied: fall back to manual selection
      window.prompt('Copy this link:', shareUrl)
    }
    setCopied(true)
    setTimeout(() => setCopied(false), 1600)
  }

  return (
    <section className={`share-card${large ? ' share-large' : ''}`} aria-label="Share this poll">
      <h3 className="share-title">Share this poll</h3>
      <div className="share-body">
        {qr ? <img className={`qr${large ? ' qr-large' : ''}`} src={qr} alt={`QR code linking to ${shareUrl}`} /> : <div className={`qr qr-placeholder${large ? ' qr-large' : ''}`} aria-hidden="true" />}
        <div className="share-actions">
          <code className="share-url">{shareUrl}</code>
          <button type="button" className="btn btn-primary" onClick={copy}>
            {copied ? 'Copied!' : 'Copy link'}
          </button>
          {!large && (
            <a className="btn btn-ghost" href={`/p/${pollId}/present`}>
              Open presenter view
            </a>
          )}
        </div>
      </div>
      {API !== '' && <p className="share-note">API: <code>{API}</code></p>}
    </section>
  )
}
