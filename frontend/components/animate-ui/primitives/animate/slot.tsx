'use client';

import * as React from 'react';
import { motion, isMotionComponent, type HTMLMotionProps } from 'motion/react';
import { Slot as RadixSlot } from 'radix-ui';

type WithAsChild<Base extends object> =
  | (Base & { asChild: true; children: React.ReactElement })
  | (Base & { asChild?: false | undefined });

type SlotProps = HTMLMotionProps<'span'>;

// 复用同一组件类型，由 Radix 合并子元素的 ref、事件和样式。
const MotionSlot = motion.create(RadixSlot.Root);

function Slot({ children, ...props }: SlotProps) {
  if (!React.isValidElement(children)) return null;
  if (typeof children.type !== 'string' && isMotionComponent(children.type)) {
    // 已有 motion 子组件直接接收动画属性，避免再包一层 motion。
    const slotProps = props as React.ComponentProps<typeof RadixSlot.Root>;
    return <RadixSlot.Root {...slotProps}>{children}</RadixSlot.Root>;
  }
  return <MotionSlot {...props}>{children}</MotionSlot>;
}

export { Slot, type SlotProps, type WithAsChild };
