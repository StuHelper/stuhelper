type Series = { values: number[] }
type Frame = { node: WechatMiniprogram.Canvas; width: number; height: number; color: string }
type Swatch = { backgroundColor: string }

function paint(frame: Frame, series: Series[], colors: Swatch[]) {
  const { node, width, height, color } = frame
  const scale = Math.min(3, wx.getWindowInfo().pixelRatio)
  node.width = Math.round(width * scale)
  node.height = Math.round(height * scale)
  const ctx = node.getContext('2d')
  ctx.scale(scale, scale)
  const x = width / 2
  const y = height * 0.55
  const radius = Math.max(0, Math.min(x, y) - 3)
  function polygon(values: number[] | number) {
    ctx.beginPath()
    for (let i = 0; i < 5; i++) {
      const r = (radius * (typeof values === 'number' ? values : values[i])) / 5
      const angle = Math.PI * ((2 * i) / 5 - 0.5)
      if (i === 0) ctx.moveTo(x, y - r)
      else ctx.lineTo(x + r * Math.cos(angle), y + r * Math.sin(angle))
    }
    ctx.closePath()
  }
  ctx.strokeStyle = color
  ctx.lineWidth = 1
  for (let i = 0; i < 5; i++) {
    polygon(i + 1)
    ctx.stroke()
    const angle = Math.PI * ((2 * i) / 5 - 0.5)
    ctx.beginPath()
    ctx.moveTo(x, y)
    ctx.lineTo(x + radius * Math.cos(angle), y + radius * Math.sin(angle))
    ctx.stroke()
  }
  ctx.lineWidth = 2
  series.forEach(({ values }, index) => {
    polygon(values)
    ctx.strokeStyle = ctx.fillStyle = colors[index].backgroundColor
    ctx.globalAlpha = 0.15
    ctx.fill()
    ctx.globalAlpha = 1
    ctx.stroke()
  })
}

// A query issued for a previous term/theme must not repaint a newer chart.
const pending = new WeakMap<object, object>()
Component({
  properties: {
    axes: Array,
    series: Array,
    subject: String,
    dir: String,
    theme: String,
  },
  lifetimes: {
    ready() {
      pending.set(this, {})
      this.draw()
    },
    detached() {
      pending.delete(this)
    },
  },
  pageLifetimes: {
    resize() {
      this.draw()
    },
  },
  observers: {
    'series, theme, dir'() {
      this.draw()
    },
  },
  methods: {
    draw() {
      if (!pending.has(this)) return
      const ticket = {}
      pending.set(this, ticket)
      // Observers run before the updated legend has been laid out.
      wx.nextTick(() => {
        if (pending.get(this) !== ticket) return
        const query = this.createSelectorQuery()
        query.select('#radar').fields({ node: true, size: true, computedStyle: ['color'] })
        query.selectAll('.radar-dot').fields({ computedStyle: ['backgroundColor'] })
        query.exec(([frame, colors]) => {
          if (pending.get(this) !== ticket || !frame?.node || !frame.width || !frame.height) return
          const series = this.data.series as Series[]
          if (colors?.length === series.length) paint(frame, series, colors)
        })
      })
    },
  },
})

export {}
