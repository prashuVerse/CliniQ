"use client";
import React, { createContext, useCallback, useContext, useEffect, useState } from 'react';
import {
  deletePrescription,
  getMyPatientProfile,
  getPrescriptions,
  type PatientProfile,
  type Prescription,
} from './api';

export type Reminder = {
  id: string;
  medicine: string;
  time: string;
  days: string[];
  active: boolean;
};

type AppContextType = {
  patient: PatientProfile | null;
  profileLoading: boolean;
  profileError: string | null;
  refreshProfile: () => Promise<void>;
  records: Prescription[];
  recordsLoading: boolean;
  recordsError: string | null;
  refreshRecords: () => Promise<void>;
  deleteRecord: (id: number) => Promise<boolean>;
  reminders: Reminder[];
  addReminder: (reminder: Reminder) => void;
  toggleReminder: (id: string) => void;
  deleteReminder: (id: string) => void;
};

const AppContext = createContext<AppContextType | undefined>(undefined);

export function AppProvider({ children }: { children: React.ReactNode }) {
  const [patient, setPatient] = useState<PatientProfile | null>(null);
  const [profileLoading, setProfileLoading] = useState(true);
  const [profileError, setProfileError] = useState<string | null>(null);
  const [records, setRecords] = useState<Prescription[]>([]);
  const [recordsLoading, setRecordsLoading] = useState(true);
  const [recordsError, setRecordsError] = useState<string | null>(null);
  const [reminders, setReminders] = useState<Reminder[]>([]);

  const refreshProfile = useCallback(async () => {
    setProfileLoading(true);
    setProfileError(null);
    const response = await getMyPatientProfile();
    if (response.success && response.data) {
      setPatient(response.data);
    } else {
      setPatient(null);
      setProfileError(response.error || 'Unable to load patient profile.');
    }
    setProfileLoading(false);
  }, []);

  const refreshRecords = useCallback(async () => {
    setRecordsLoading(true);
    setRecordsError(null);
    const response = await getPrescriptions();
    if (response.success && response.data) {
      setRecords(response.data.prescriptions || []);
    } else {
      setRecords([]);
      setRecordsError(response.error || 'Unable to load medical records.');
    }
    setRecordsLoading(false);
  }, []);

  useEffect(() => {
    const loadPatientDashboard = async () => {
      await Promise.all([refreshProfile(), refreshRecords()]);
    };
    void loadPatientDashboard();
  }, [refreshProfile, refreshRecords]);

  const deleteRecord = async (id: number) => {
    setRecordsError(null);
    const response = await deletePrescription(id);
    if (!response.success) {
      setRecordsError(response.error || 'Unable to delete medical record.');
      return false;
    }
    await refreshRecords();
    return true;
  };

  const addReminder = (reminder: Reminder) => setReminders((prev) => [...prev, reminder]);
  const toggleReminder = (id: string) => setReminders((prev) => prev.map((r) => r.id === id ? { ...r, active: !r.active } : r));
  const deleteReminder = (id: string) => setReminders((prev) => prev.filter((r) => r.id !== id));

  return (
    <AppContext.Provider value={{
      patient,
      profileLoading,
      profileError,
      refreshProfile,
      records,
      recordsLoading,
      recordsError,
      refreshRecords,
      deleteRecord,
      reminders,
      addReminder,
      toggleReminder,
      deleteReminder,
    }}>
      {children}
    </AppContext.Provider>
  );
}

export function useAppContext() {
  const context = useContext(AppContext);
  if (!context) throw new Error('useAppContext must be used within AppProvider');
  return context;
}
