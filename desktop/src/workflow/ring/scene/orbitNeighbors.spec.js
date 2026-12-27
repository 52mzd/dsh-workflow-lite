import { expect, it } from 'vitest'
import { visitNeighbours } from './orbitNeighbors.js'

it('retains grid and tie order, with at most three local neighbours and no duplicate pairs', () => {
  const edges = []
  visitNeighbours(
    [0, 0.1, 0, 0, -0.1, 1.79, -1.79],
    [0, 0, 0.1, 0, 0, 0, 0],
    [0, 0, 0, 0.1, 0, 0, 0],
    [0, 0, 0, 0, 0, 0, 0],
    (i, j) => edges.push([i, j]),
  )
  expect(edges.slice(0, 3)).toEqual([
    [0, 4],
    [0, 1],
    [0, 2],
  ])
  expect(edges).toContainEqual([3, 0])
  expect(edges.flat().every((i) => i <= 4)).toBe(true)
  expect(new Set(edges.map(([i, j]) => [i, j].sort().join(','))).size).toBe(edges.length)
})

it('retains the larger background reach and the adjacent-cell limit', () => {
  const links = (group, dx) => {
    const edges = []
    visitNeighbours([0.12, 0.12 + dx], [0, 0], [0, 0], [group, 0], (i, j) => edges.push([i, j]))
    return edges
  }
  expect(links(0, 0.24)).toEqual([])
  expect(links(13, 0.24)).toEqual([])
  const edges = []
  visitNeighbours([0, 0.24], [0, 0], [0, 0], [13, 0], (i, j) => edges.push([i, j]))
  expect(edges).toEqual([[0, 1]])
})
