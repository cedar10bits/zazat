import React from "react";

export function Button({ label, onClick }) {
  return <button onClick={onClick}>{label}</button>;
}

export const Card = (props) => (
  <div className="card">{props.children}</div>
);

const List = ({ items }) => <ul>{items.map((i) => <li key={i}>{i}</li>)}</ul>;

export default List;
