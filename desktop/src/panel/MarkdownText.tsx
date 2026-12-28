import { memo, useMemo } from 'react'
import MarkdownIt from 'markdown-it'
import cjkFriendly from 'markdown-it-cjk-friendly'
import './MarkdownText.css'

// Render untrusted project documents as Markdown. Never load images or local paths.
const md = MarkdownIt({ html: false }).use(cjkFriendly)
md.validateLink = (href) => /^https?:\/\//i.test(href)
md.renderer.rules.link_open = (tokens, index, options, _env, self) => {
  tokens[index].attrSet('rel', 'noopener noreferrer')
  tokens[index].attrSet('target', '_blank')
  return self.renderToken(tokens, index, options)
}
md.renderer.rules.image = (tokens, index) => md.utils.escapeHtml(tokens[index].content || '图片')

interface MarkdownProps {
  text: string
  labels: { code: { copyLabel: string; copiedLabel: string } }
}
for (const kind of ['fence', 'code_block'] as const) {
  const render = md.renderer.rules[kind]!
  md.renderer.rules[kind] = (tokens, index, options, env, self) => {
    const copy = md.utils.escapeHtml(typeof env?.copyLabel === 'string' ? env.copyLabel : '复制')
    const code = render(tokens, index, options, env, self)
    return (
      '<div class="srp-code"><button type="button" data-copy="">' +
      copy +
      '</button>' +
      code +
      '</div>'
    )
  }
}

export const MarkdownText = memo(function MarkdownText({ text, labels }: MarkdownProps) {
  const { copyLabel, copiedLabel } = labels.code
  const html = useMemo(() => ({ __html: md.render(text, { copyLabel }) }), [text, copyLabel])
  return (
    <div
      className="srp-markdown"
      dangerouslySetInnerHTML={html}
      onClick={async (e) => {
        const button = e.target
        if (!(button instanceof HTMLButtonElement) || !button.hasAttribute('data-copy')) return
        const code = button.parentElement?.querySelector('code')
        if (!code) return
        try {
          await navigator.clipboard.writeText(code.textContent ?? '')
          button.textContent = copiedLabel
        } catch {
          window.getSelection()?.selectAllChildren(code)
          button.textContent = '已选中，请手动复制'
        }
        window.setTimeout(() => {
          button.textContent = copyLabel
        }, 1700)
      }}
    />
  )
})
