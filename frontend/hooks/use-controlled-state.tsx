import * as React from 'react';

interface CommonControlledStateProps<T> {
  value?: T;
  defaultValue?: T;
}

/**
 * 受控状态 Hook
 * 用于处理受控和非受控组件的状态管理
 * 
 * @example
 * ```tsx
 * const [value, setValue] = useControlledState({ value: propValue, onChange: console.log })
 * ```
 */
export function useControlledState<T, Rest extends unknown[] = []>(
  props: CommonControlledStateProps<T> & {
    onChange?: (value: T, ...args: Rest) => void;
  },
): readonly [T, (next: T, ...args: Rest) => void] {
  const { value, defaultValue, onChange } = props;

  const [state, setInternalState] = React.useState<T>(
    value !== undefined ? value : (defaultValue as T),
  );

  const controlled = value !== undefined;

  const setState = React.useCallback(
    (next: T, ...args: Rest) => {
      if (!controlled) setInternalState(next);
      onChange?.(next, ...args);
    },
    [controlled, onChange],
  );

  return [controlled ? value : state, setState] as const;
}
