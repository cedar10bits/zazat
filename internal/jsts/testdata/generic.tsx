export const Generic = <T,>(props: { value: T }) => <span>{String(props.value)}</span>;

export function App(): JSX.Element {
  return <Generic value={1} />;
}

interface Props {
  title: string;
}

export default function Page({ title }: Props) {
  return <h1>{title}</h1>;
}
