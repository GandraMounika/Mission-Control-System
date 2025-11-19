import axios from "axios";

const api = axios.create({
  baseURL: "http://localhost:8000",
});

export const apiService = {
  createMission: (data) => api.post("/missions", data).then((res) => res.data),
  getAllMissions: () => api.get("/missions").then((res) => res.data),
};
