import { useState } from 'react'
import { format } from 'date-fns'
import type { LogEntry } from '../../api/logs'

interface Props {
  log: LogEntry
  onClose: () => void
}

export default function LogRow({ log, onClose }: Props) {
  const [copied, setCopied] = useState(false)

  let parsedJson: unknown = null
  if (log.parsed && log.parsed !== '{}' && log.parsed !== 'null' && log.parsed !== '') {
    try {
      parsedJson = JSON.parse(log.parsed)
    } catch {
      parsedJson = null
    }
  }

  const hasParsed =
    parsedJson !== null &&
    typeof parsedJson === 'object' &&
    Object.keys(parsedJson as object).length > 0

  const hasTags = log.tags && Object.keys(log.tags).length > 0

  function copyAsJson() {
    const payload = JSON.stringify(log, null, 2)
    navigator.clipboard.writeText(payload).then(() => {
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    })
  }

  let formattedTs = log.ts
  try {
    formattedTs = format(new Date(log.ts), 'yyyy-MM-dd HH:mm:ss.SSS zzz')
  } catch {
    // keep original
  }

  return (
    <tr>
      <td colSpan={5} className="p-0">
        <div className="bg-[#0f1117] border-t border-b border-[#2a2d3e] px-5 py-4 space-y-4">
          {/* Header row */}
          <div className="flex items-start justify-between gap-4">
            <div>
              <div className="text-xs text-gray-500 uppercase tracking-wider mb-1">Timestamp</div>
              <div className="font-mono text-sm text-gray-200">{formattedTs}</div>
            </div>
            <div className="flex gap-2 shrink-0">
              <button
                onClick={copyAsJson}
                className="
                  inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md text-xs font-medium
                  bg-[#1a1d27] border border-[#2a2d3e] text-gray-400
                  hover:text-gray-200 hover:bg-[#252840] transition-colors
                "
              >
                {copied ? (
                  <>
                    <svg className="w-3.5 h-3.5 text-green-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                      <path strokeLinecap="round" strokeLinejoin="round" d="M5 13l4 4L19 7" />
                    </svg>
                    Copied
                  </>
                ) : (
                  <>
                    <svg className="w-3.5 h-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                      <path strokeLinecap="round" strokeLinejoin="round" d="M8 16H6a2 2 0 01-2-2V6a2 2 0 012-2h8a2 2 0 012 2v2m-6 12h8a2 2 0 002-2v-8a2 2 0 00-2-2h-8a2 2 0 00-2 2v8a2 2 0 002 2z" />
                    </svg>
                    Copy as JSON
                  </>
                )}
              </button>
              <button
                onClick={onClose}
                className="
                  p-1.5 rounded-md text-gray-600
                  hover:text-gray-300 hover:bg-[#1a1d27] transition-colors
                "
                aria-label="Close detail"
              >
                <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                  <path strokeLinecap="round" strokeLinejoin="round" d="M6 18L18 6M6 6l12 12" />
                </svg>
              </button>
            </div>
          </div>

          {/* Message */}
          <div>
            <div className="text-xs text-gray-500 uppercase tracking-wider mb-1.5">Message</div>
            <div className="font-mono text-sm text-gray-100 whitespace-pre-wrap break-all leading-relaxed">
              {log.message}
            </div>
          </div>

          {/* Parsed JSON */}
          {hasParsed && (
            <div>
              <div className="text-xs text-gray-500 uppercase tracking-wider mb-1.5">Parsed Fields</div>
              <pre className="
                font-mono text-xs text-green-400 bg-[#1a1d27] border border-[#2a2d3e]
                rounded-lg p-3 overflow-x-auto whitespace-pre-wrap leading-relaxed
              ">
                {JSON.stringify(parsedJson, null, 2)}
              </pre>
            </div>
          )}

          {/* Tags */}
          {hasTags && (
            <div>
              <div className="text-xs text-gray-500 uppercase tracking-wider mb-1.5">Tags</div>
              <div className="flex flex-wrap gap-1.5">
                {Object.entries(log.tags).map(([k, v]) => (
                  <span
                    key={k}
                    className="
                      inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-xs
                      bg-[#252840] border border-[#3a3d5e] text-gray-300 font-mono
                    "
                  >
                    <span className="text-blue-400">{k}</span>
                    <span className="text-gray-600">=</span>
                    <span>{v}</span>
                  </span>
                ))}
              </div>
            </div>
          )}
        </div>
      </td>
    </tr>
  )
}
