export const Panel = ({ title }) => <section>{title}</section>;
export function Button({ label = <b>hello</b> }) {
  return <button>{label}</button>;
}
