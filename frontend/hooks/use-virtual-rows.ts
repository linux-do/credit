"use client"

import { useLayoutEffect, useState, useSyncExternalStore } from "react"
import {
  Virtualizer,
  elementScroll,
  observeElementOffset,
  observeElementRect,
  type VirtualItem,
} from "@tanstack/react-virtual"

interface RowOptions {
  count: number
  getScrollElement: () => Element | null
  estimateSize: () => number
  getItemKey?: (index: number) => string | number
  overscan: number
}

const empty = { items: [] as VirtualItem[], totalSize: 0 }

function createRowStore() {
  let snapshot = empty
  const listeners = new Set<() => void>()

  function publish() {
    const items = virtualizer.getVirtualItems()
    const totalSize = virtualizer.getTotalSize()
    if (items === snapshot.items && totalSize === snapshot.totalSize) return
    snapshot = { items, totalSize }
    listeners.forEach(notify => notify())
  }

  const virtualizer = new Virtualizer<Element, Element>({
    count: 0,
    getScrollElement: () => null,
    estimateSize: () => 0,
    observeElementRect,
    observeElementOffset,
    scrollToFn: elementScroll,
    onChange: publish,
  })

  return {
    subscribe(notify: () => void) {
      listeners.add(notify)
      return () => { listeners.delete(notify) }
    },
    getSnapshot: () => snapshot,
    measureElement: virtualizer.measureElement,
    mount: virtualizer._didMount,
    update(options: RowOptions) {
      virtualizer.setOptions({ ...virtualizer.options, ...options })
      virtualizer._willUpdate()
      publish()
    },
  }
}

/** 在提交阶段同步 TanStack 测量值，渲染只读取行快照，避免缓存可变实例的方法结果。 */
export function useVirtualRows(options: RowOptions) {
  const [store] = useState(createRowStore)
  const snapshot = useSyncExternalStore(store.subscribe, store.getSnapshot, () => empty)
  useLayoutEffect(() => store.mount(), [store])
  useLayoutEffect(() => { store.update(options) })

  const items = snapshot.items
  const last = items[items.length - 1]
  return {
    items: last && last.index >= options.count ? items.filter(item => item.index < options.count) : items,
    totalSize: snapshot.totalSize,
    measureElement: store.measureElement,
  }
}
