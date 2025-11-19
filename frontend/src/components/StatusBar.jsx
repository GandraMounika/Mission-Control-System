import React from "react";

const StatusBar = ({ status }) => {
  return (
    <div className={`status-indicator ${status}`}>
      ● {status.toUpperCase()}
    </div>
  );
};

export default StatusBar;
