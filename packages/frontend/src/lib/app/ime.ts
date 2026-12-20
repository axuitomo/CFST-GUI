/** 键盘事件是否处于输入法组合输入（如拼音联想选词）期间。 */
export function isImeComposing(event: KeyboardEvent): boolean {
  return event.isComposing === true || event.keyCode === 229;
}

/** input 事件是否处于输入法组合输入期间。 */
export function isComposingInputEvent(event: Event): boolean {
  return (event as InputEvent).isComposing === true;
}
