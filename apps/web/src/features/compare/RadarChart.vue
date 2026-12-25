<script setup lang="ts">
import { computed } from 'vue'

export interface RadarSeries {
  id: string
  label: string
  values: [number, number, number, number, number]
}

const props = defineProps<{
  axes: [string, string, string, string, string]
  series: RadarSeries[]
}>()

const colors = ['#2563eb', '#16a34a', '#ea580c', '#9333ea']
const cx = 140
const cy = 135
const radius = 88

function point(index: number, ratio: number) {
  const angle = -Math.PI / 2 + (index * 2 * Math.PI) / 5
  return {
    x: cx + Math.cos(angle) * radius * ratio,
    y: cy + Math.sin(angle) * radius * ratio,
  }
}

const rings = [0.2, 0.4, 0.6, 0.8, 1].map((r) =>
  Array.from({ length: 5 }, (_, i) => point(i, r))
    .map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`)
    .join(' '),
)

const axisLines = Array.from({ length: 5 }, (_, i) => {
  const end = point(i, 1)
  const label = point(i, 1.24)
  return { x2: end.x, y2: end.y, lx: label.x, ly: label.y }
})

const polygons = computed(() =>
  props.series.map((s, idx) => ({
    ...s,
    color: colors[idx % colors.length]!,
    points: s.values
      .map((v, i) => point(i, Math.max(0, Math.min(5, v)) / 5))
      .map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`)
      .join(' '),
  })),
)
</script>

<template>
  <div class="radar-wrap stack-sm">
    <svg viewBox="0 0 280 270" class="radar-svg" role="img" :aria-label="axes.join(', ')">
      <polygon
        v-for="(ring, idx) in rings"
        :key="idx"
        :points="ring"
        fill="none"
        stroke="var(--separator)"
        stroke-width="1"
      />
      <line
        v-for="(axis, idx) in axisLines"
        :key="idx"
        :x1="cx"
        :y1="cy"
        :x2="axis.x2"
        :y2="axis.y2"
        stroke="var(--separator)"
        stroke-width="1"
      />
      <polygon
        v-for="poly in polygons"
        :key="poly.id"
        :points="poly.points"
        :fill="poly.color"
        fill-opacity="0.18"
        :stroke="poly.color"
        stroke-width="2"
      />
      <text
        v-for="(axis, idx) in axisLines"
        :key="'l' + idx"
        :x="axis.lx"
        :y="axis.ly"
        text-anchor="middle"
        dominant-baseline="middle"
        fill="var(--label-2)"
        font-size="11"
      >
        {{ axes[idx] }}
      </text>
    </svg>
    <ul class="radar-legend row">
      <li v-for="poly in polygons" :key="poly.id" class="row small">
        <span class="swatch" :style="{ background: poly.color }" aria-hidden="true" />
        <bdi>{{ poly.label }}</bdi>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.radar-wrap { align-items: center; }
.radar-svg { width: 100%; max-width: 22rem; height: auto; }
.radar-legend { list-style: none; padding: 0; margin: 0; flex-wrap: wrap; gap: 0.5rem 1rem; justify-content: center; }
.swatch { display: inline-block; width: 10px; height: 10px; border-radius: 50%; }
</style>
