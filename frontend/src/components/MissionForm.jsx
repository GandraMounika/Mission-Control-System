import React, { useState } from "react";
import { apiService } from "../services/api";

const MissionForm = ({ onCreated }) => {
  const [objective, setObjective] = useState("");
  const [loading, setLoading] = useState(false);

  const submit = async (e) => {
    e.preventDefault();
    if (!objective.trim()) return;

    setLoading(true);
    try {
      await apiService.createMission({ objective });
      setObjective("");
      onCreated();
    } catch (err) {
      alert("Error: " + err.message);
    }
    setLoading(false);
  };

  return (
    <form className="mission-form" onSubmit={submit}>
      <label>Objective</label>
      <textarea
        value={objective}
        onChange={(e) => setObjective(e.target.value)}
        placeholder="Enter mission objective..."
      />

      <button disabled={loading}>
        {loading ? "Creating..." : "Create Mission"}
      </button>
    </form>
  );
};

export default MissionForm;
