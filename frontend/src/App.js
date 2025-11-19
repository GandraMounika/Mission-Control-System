import React, { useEffect, useState } from "react";
import MissionForm from "./components/MissionForm";
import MissionList from "./components/MissionList";
import StatusBar from "./components/StatusBar";
import { apiService } from "./services/api";
import "./App.css";

const App = () => {
  const [missions, setMissions] = useState([]);
  const [serverStatus, setServerStatus] = useState("checking");

  const loadMissions = async () => {
    try {
      const resp = await apiService.getAllMissions();
      setMissions(prev => {
        const existing = [...prev];
        
        resp.missions.forEach(m => {
          const index = existing.findIndex(x => x.mission_id === m.mission_id);
          if (index === -1) {
            // new mission → push at end
            existing.push(m);
          } else {
            // update existing mission
            existing[index] = { ...existing[index], ...m };
          }
        });

        return existing;
      });

      setServerStatus("online");
    } catch {
      setServerStatus("offline");
    }
  };

  useEffect(() => {
    loadMissions();
    const int = setInterval(loadMissions, 5000);
    return () => clearInterval(int);
  }, []);

  return (
    <div className="container">

      <header className="header">
        <h1 className="title">Mission Control Dashboard</h1>
        <div className="header-status">
          <StatusBar status={serverStatus} />
        </div>
      </header>

      <div className="layout">
        <div className="card">
          <h2>Create Mission</h2>
          <MissionForm onCreated={loadMissions} />
        </div>

        <div className="card">
          <h2>Mission Status</h2>
          <MissionList missions={missions} />
        </div>
      </div>
    </div>
  );
};

export default App;
