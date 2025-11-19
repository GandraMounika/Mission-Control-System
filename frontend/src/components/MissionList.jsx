import React from "react";

const MissionList = ({ missions }) => {
  if (!missions.length)
    return <p className="empty-text">No missions created yet.</p>;

  return (
    <div className="mission-list">
      {missions.map((m, index) => (
        <div className="mission-card" key={m.mission_id}>
          <div className="mission-header">
            <span className="mission-name">Mission {index + 1}</span>
            <span className={`status-badge ${m.status.toLowerCase()}`}>
              {m.status.replace("_", " ")}
            </span>
          </div>

          <div className="mission-id">
            ID: {m.mission_id.slice(0, 10)}...
          </div>
        </div>
      ))}
    </div>
  );
};

export default MissionList;
