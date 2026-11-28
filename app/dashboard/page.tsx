"use client";
import { useRef, useState, useEffect } from "react";
import { AppProvider, useAppContext, type Reminder } from "../../lib/store";
import { containerVariants, itemVariants } from "../../lib/animation";
import { 
  Sparkles, Activity, Clock, Plus, Trash2, Bell, BellOff,
  User, UploadCloud, FileText, AlertTriangle,
  QrCode, X, ShieldCheck, RefreshCw, File, Loader2
} from "lucide-react";
import { motion, AnimatePresence } from "framer-motion";
import { analyzeMyRecords, generateQRCode, uploadPrescription, type AnalysisResponse } from "../../lib/api";

// --- WRAPPER COMPONENT ---
export default function DashboardPage() {
  return (
    <AppProvider>
      <PatientDashboardContent />
    </AppProvider>
  );
}

// --- MAIN CONTENT ---
function PatientDashboardContent() {
  const { 
    patient, profileLoading, profileError, refreshProfile,
    records, recordsLoading, recordsError, refreshRecords, deleteRecord,
    reminders, addReminder, toggleReminder, deleteReminder
  } = useAppContext();

  // State Management
  const [isUploading, setIsUploading] = useState(false);
  const [uploadError, setUploadError] = useState<string | null>(null);
  const [uploadSuccess, setUploadSuccess] = useState<string | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [showQR, setShowQR] = useState(false);
  const [newMedName, setNewMedName] = useState("");
  const [newMedTime, setNewMedTime] = useState("");
  const [isAnalyzing, setIsAnalyzing] = useState(false);
  const [analysisError, setAnalysisError] = useState<string | null>(null);
  const [analysis, setAnalysis] = useState<AnalysisResponse | null>(null);

  // QR Code State
  const [qrLoading, setQrLoading] = useState(false);
  const [qrCode, setQrCode] = useState<string | null>(null);
  const [qrToken, setQrToken] = useState<string | null>(null);
  const [qrExpiresAt, setQrExpiresAt] = useState<string | null>(null);
  const [qrError, setQrError] = useState<string | null>(null);
  const [qrDuration, setQrDuration] = useState(15);
  const [qrAccessLevel, setQrAccessLevel] = useState<"BASIC" | "FULL">("FULL");

  const patientName = patient?.name || (profileLoading ? "Loading patient…" : "Patient account");

  const handleFileSelected = async (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file) return;

    setUploadError(null);
    setUploadSuccess(null);
    const extension = file.name.toLowerCase().split(".").pop();
    if (extension !== "pdf" && extension !== "txt") {
      setUploadError("Only PDF and TXT files are supported.");
      return;
    }
    if (file.size === 0 || file.size > 10 * 1024 * 1024) {
      setUploadError("Choose a file between 1 byte and 10MB.");
      return;
    }

    setIsUploading(true);
    try {
      const response = await uploadPrescription(file);
      if (!response.success) {
        setUploadError(response.error || "Upload failed. Please try again.");
        return;
      }
      setUploadSuccess(`${file.name} uploaded successfully.`);
      setAnalysis(null);
      setAnalysisError(null);
      await refreshRecords();
    } catch (error) {
      setUploadError(error instanceof Error ? error.message : "Upload failed. Please try again.");
    } finally {
      setIsUploading(false);
    }
  };

  const handleDeleteRecord = async (id: number) => {
    if (!window.confirm("Delete this medical record?")) return;
    setUploadError(null);
    setUploadSuccess(null);
    if (await deleteRecord(id)) {
      setUploadSuccess("Medical record deleted.");
      setAnalysis(null);
      setAnalysisError(null);
    }
  };

  const handleAnalyzeRecords = async () => {
    setIsAnalyzing(true);
    setAnalysisError(null);
    setAnalysis(null);
    try {
      const response = await analyzeMyRecords();
      if (!response.success || !response.data) {
        setAnalysisError(response.error || "Unable to analyze your records. Please try again.");
        return;
      }
      setAnalysis(response.data);
    } catch (error) {
      setAnalysisError(error instanceof Error ? error.message : "Unable to analyze your records. Please try again.");
    } finally {
      setIsAnalyzing(false);
    }
  };

  // --- LOGIC: ADD REMINDER ---
  const handleAddReminder = (e: React.FormEvent) => {
    e.preventDefault();
    if (!newMedName || !newMedTime) return;

    const newReminder: Reminder = {
      id: Math.random().toString(),
      medicine: newMedName,
      time: newMedTime,
      days: ["Daily"],
      active: true
    };

    addReminder(newReminder);
    setNewMedName("");
    setNewMedTime("");
  };

  // --- LOGIC: GENERATE QR CODE ---
  const handleGenerateQR = async () => {
    setQrLoading(true);
    setQrError(null);
    setQrCode(null);

    try {
      const response = await generateQRCode(qrDuration, qrAccessLevel);

      if (response.success && response.data) {
        setQrCode(response.data.qr_code);
        setQrToken(response.data.token);
        setQrExpiresAt(response.data.expires_at);
      } else {
        setQrError(response.error || "Failed to generate QR code");
      }
    } catch (err) {
      setQrError("Error generating QR code. Please try again.");
      console.error(err);
    } finally {
      setQrLoading(false);
    }
  };

  // Generate QR when modal opens
  useEffect(() => {
    if (showQR && !qrCode && !qrLoading) {
      handleGenerateQR();
    }
  }, [showQR]);

  // Calculate time remaining
  const getTimeRemaining = () => {
    if (!qrExpiresAt) return null;
    const now = new Date();
    const expiry = new Date(qrExpiresAt);
    const diff = expiry.getTime() - now.getTime();
    if (diff <= 0) return "Expired";
    const mins = Math.floor(diff / 60000);
    const secs = Math.floor((diff % 60000) / 1000);
    return `${mins}m ${secs}s`;
  };

  return (
    <div className="min-h-screen bg-slate-50 relative selection:bg-blue-100 selection:text-blue-900">
      
      {/* Background Decor */}
      <div className="fixed inset-0 z-0 bg-[radial-gradient(ellipse_at_top_right,_var(--tw-gradient-stops))] from-blue-100/40 via-transparent to-transparent pointer-events-none"></div>

      {/* --- TOP NAVBAR --- */}
      <nav className="sticky top-0 z-50 bg-white/80 backdrop-blur-xl border-b border-slate-200/60 px-6 py-4 flex justify-between items-center transition-all">
        <div className="flex items-center gap-3 font-bold text-xl text-slate-800 tracking-tight">
          <div className="bg-gradient-to-br from-blue-600 to-indigo-600 p-2 rounded-xl shadow-lg shadow-blue-500/20">
            <Activity className="text-white h-5 w-5" />
          </div>
          <div>
            VitalSync <span className="text-slate-400 font-medium text-sm ml-1 hidden sm:inline-block">| Patient Portal</span>
          </div>
        </div>

        <div className="flex items-center gap-4">
           <button 
             onClick={() => setShowQR(true)}
             className="flex items-center gap-2 px-3 py-2 bg-slate-100 hover:bg-slate-200 text-slate-700 rounded-lg text-sm font-bold transition-colors"
           >
             <QrCode size={18} /> <span className="hidden sm:inline">My Patient QR</span>
           </button>

           <div className="text-right hidden md:block">
              <p className="text-sm font-bold text-slate-900">{patientName}</p>
              <p className="text-xs text-slate-500 font-mono">ID: {patient?.patient_id || (profileLoading ? "Loading…" : "Unavailable")}</p>
           </div>
           <div className="h-10 w-10 bg-gradient-to-br from-blue-100 to-slate-100 rounded-full flex items-center justify-center text-blue-700 font-bold border border-white shadow-sm ring-1 ring-slate-100">
              {patientName.charAt(0)}
           </div>
        </div>
      </nav>

      {/* --- QR MODAL --- */}
      <AnimatePresence>
        {showQR && (
          <motion.div 
            initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }}
            className="fixed inset-0 z-[100] flex items-center justify-center bg-slate-900/60 backdrop-blur-sm p-4"
            onClick={() => { setShowQR(false); setQrCode(null); setQrError(null); }}
          >
            <motion.div 
              initial={{ scale: 0.9, y: 20 }} animate={{ scale: 1, y: 0 }} exit={{ scale: 0.9, y: 20 }}
              onClick={(e) => e.stopPropagation()}
              className="bg-white w-full max-w-sm rounded-3xl overflow-hidden shadow-2xl relative"
            >
              <div className="bg-gradient-to-r from-blue-600 to-indigo-600 p-6 text-white text-center relative">
                <button onClick={() => { setShowQR(false); setQrCode(null); setQrError(null); }} className="absolute top-4 right-4 p-1 bg-white/20 hover:bg-white/30 rounded-full transition"><X size={20} /></button>
                <div className="inline-flex p-3 bg-white/10 rounded-full mb-3 backdrop-blur-md border border-white/20"><ShieldCheck size={32} /></div>
                <h2 className="text-xl font-bold">Temporary Access QR</h2>
                <p className="text-blue-100 text-sm opacity-90">Doctor can scan to view your records</p>
              </div>
              
              <div className="p-6 flex flex-col items-center text-center">
                {/* QR Code Display */}
                <div className="bg-white p-4 rounded-2xl border-2 border-dashed border-slate-200 shadow-sm mb-4 min-h-[200px] flex items-center justify-center">
                  {qrLoading ? (
                    <div className="flex flex-col items-center gap-3">
                      <Loader2 size={48} className="text-blue-600 animate-spin" />
                      <p className="text-sm text-slate-500">Generating secure QR...</p>
                    </div>
                  ) : qrError ? (
                    <div className="flex flex-col items-center gap-3 text-red-500">
                      <AlertTriangle size={48} />
                      <p className="text-sm">{qrError}</p>
                    </div>
                  ) : qrCode ? (
                    <img 
                      src={`data:image/png;base64,${qrCode}`} 
                      alt="Patient QR Code" 
                      className="w-48 h-48 object-contain"
                    />
                  ) : (
                    <QrCode size={180} className="text-slate-300" />
                  )}
                </div>

                {/* Patient Info */}
                <h3 className="text-xl font-bold text-slate-800">{patientName}</h3>
                
                {/* QR Status */}
                {qrCode && qrExpiresAt && (
                  <div className="mt-3 flex items-center gap-2 text-sm text-slate-600">
                    <Clock size={16} className="text-blue-500" />
                    <span>Expires: {getTimeRemaining()}</span>
                  </div>
                )}

                {/* Access Level Badge */}
                {qrCode && (
                  <div className={`mt-2 px-3 py-1 rounded-full text-xs font-bold ${qrAccessLevel === 'FULL' ? 'bg-green-100 text-green-700' : 'bg-yellow-100 text-yellow-700'}`}>
                    {qrAccessLevel} Access
                  </div>
                )}

                {/* Settings */}
                <div className="w-full mt-6 space-y-4">
                  <div className="flex items-center gap-3">
                    <label className="text-sm text-slate-600 w-24">Duration:</label>
                    <select 
                      value={qrDuration}
                      onChange={(e) => setQrDuration(Number(e.target.value))}
                      className="flex-1 px-3 py-2 border border-slate-200 rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
                    >
                      <option value={5}>5 minutes</option>
                      <option value={15}>15 minutes</option>
                      <option value={30}>30 minutes</option>
                      <option value={60}>1 hour</option>
                    </select>
                  </div>
                  
                  <div className="flex items-center gap-3">
                    <label className="text-sm text-slate-600 w-24">Access:</label>
                    <select 
                      value={qrAccessLevel}
                      onChange={(e) => setQrAccessLevel(e.target.value as "BASIC" | "FULL")}
                      className="flex-1 px-3 py-2 border border-slate-200 rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
                    >
                      <option value="BASIC">Basic (Summary only)</option>
                      <option value="FULL">Full (All records)</option>
                    </select>
                  </div>
                </div>

                {/* Generate New Button */}
                <button 
                  onClick={handleGenerateQR}
                  disabled={qrLoading}
                  className="w-full mt-6 py-3 flex items-center justify-center gap-2 bg-blue-600 text-white font-bold rounded-xl hover:bg-blue-700 transition disabled:opacity-50 disabled:cursor-not-allowed"
                >
                  {qrLoading ? (
                    <><Loader2 size={18} className="animate-spin" /> Generating...</>
                  ) : (
                    <><RefreshCw size={18} /> Generate New QR</>
                  )}
                </button>

                <p className="mt-4 text-xs text-slate-400">
                  QR code grants temporary access to your medical records. 
                  Only share with trusted healthcare providers.
                </p>
              </div>
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>

      {/* --- DASHBOARD GRID --- */}
      <motion.div 
        variants={containerVariants}
        initial="hidden"
        animate="visible"
        className="max-w-7xl mx-auto w-full p-6 grid grid-cols-1 lg:grid-cols-12 gap-8 relative z-10"
      >
        
        {/* ================= COLUMN 1: UPLOAD & DOCUMENTS ================= */}
        <motion.div variants={itemVariants} className="lg:col-span-3 space-y-6">
          
          {/* UPLOAD CARD */}
          <div className="bg-white rounded-3xl border border-slate-200 shadow-sm hover:shadow-md transition-shadow duration-300 overflow-hidden relative group">
              <div className="absolute top-0 left-0 w-full h-1.5 bg-gradient-to-r from-blue-500 via-indigo-500 to-cyan-500"></div>
              <div className="p-6">
                <h2 className="text-lg font-bold text-slate-800 mb-4 flex items-center gap-2">
                  <UploadCloud className="text-blue-600" size={20} /> Upload Records
                </h2>
                <input
                  ref={fileInputRef}
                  type="file"
                  accept=".pdf,.txt,application/pdf,text/plain"
                  className="hidden"
                  onChange={handleFileSelected}
                  disabled={isUploading}
                />
                <motion.div 
                  whileHover={{ scale: 1.01 }}
                  whileTap={{ scale: 0.98 }}
                  onClick={!isUploading ? () => fileInputRef.current?.click() : undefined}
                  role="button"
                  tabIndex={isUploading ? -1 : 0}
                  onKeyDown={(event) => {
                    if (!isUploading && (event.key === "Enter" || event.key === " ")) fileInputRef.current?.click();
                  }}
                  className={`border-2 border-dashed rounded-2xl p-8 flex flex-col items-center justify-center text-center cursor-pointer transition-all duration-300 relative overflow-hidden ${isUploading ? 'bg-blue-50/50 border-blue-400' : 'border-slate-300 hover:border-blue-500 hover:bg-slate-50'}`}
                >
                  <AnimatePresence mode="wait">
                    {isUploading ? (
                      <motion.div key="uploading" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} className="space-y-4">
                        <div className="relative h-12 w-12 mx-auto">
                           <div className="absolute inset-0 rounded-full border-4 border-slate-200"></div>
                           <div className="absolute inset-0 rounded-full border-4 border-t-blue-600 animate-spin"></div>
                           <Sparkles className="absolute inset-0 m-auto text-blue-600 animate-pulse" size={16} />
                        </div>
                        <div>
                          <p className="text-sm font-bold text-slate-800">Uploading record…</p>
                          <p className="text-xs text-blue-600 font-medium">Saving to your account</p>
                        </div>
                      </motion.div>
                    ) : (
                      <motion.div key="idle" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }}>
                        <div className="bg-blue-100/50 p-4 rounded-full inline-block mb-3 group-hover:bg-blue-100 transition-colors"><FileText className="h-6 w-6 text-blue-600" /></div>
                        <p className="text-sm font-bold text-slate-700">Select PDF / TXT</p>
                        <p className="text-xs text-slate-500 mt-1">Maximum file size: 10MB</p>
                      </motion.div>
                    )}
                  </AnimatePresence>
                </motion.div>
                {uploadError && <p role="alert" className="mt-3 text-sm text-red-600">{uploadError}</p>}
                {uploadSuccess && <p role="status" className="mt-3 text-sm text-green-700">{uploadSuccess}</p>}
              </div>
          </div>

          {/* RECORDED FILES LIST (Simple List - No Timeline) */}
          <div className="bg-white p-6 rounded-3xl border border-slate-200 shadow-sm">
            <h2 className="text-xs font-bold text-slate-400 uppercase tracking-widest mb-4 flex items-center gap-2">
              <FileText size={14} /> Recorded Documents
            </h2>
            <div className="space-y-2">
               {recordsLoading ? (
                 <p className="text-sm text-slate-400">Loading your documents…</p>
               ) : recordsError ? (
                 <div className="text-sm text-red-600" role="alert">
                   <p>{recordsError}</p>
                   <button onClick={() => void refreshRecords()} className="mt-2 underline">Try again</button>
                 </div>
               ) : records.length === 0 ? (
                 <p className="text-sm text-slate-400 italic">No documents uploaded yet.</p>
               ) : (
                 records.map((rec) => (
                   <div key={rec.id} className="flex items-center gap-3 p-3 bg-slate-50 rounded-xl border border-slate-100">
                      <div className="bg-white p-2 rounded-lg border border-slate-100 text-blue-500">
                        <File size={16} />
                      </div>
                      <div className="flex-1 min-w-0">
                        <p className="text-sm font-bold text-slate-700 truncate">{rec.file_name}</p>
                        <p className="text-[10px] text-slate-400">{new Date(rec.upload_date).toLocaleDateString()} • {rec.file_type.toUpperCase()}</p>
                      </div>
                      <button
                        onClick={() => void handleDeleteRecord(rec.id)}
                        className="p-2 text-slate-400 hover:text-red-600 hover:bg-red-50 rounded-lg"
                        title={`Delete ${rec.file_name}`}
                        aria-label={`Delete ${rec.file_name}`}
                      >
                        <Trash2 size={16} />
                      </button>
                   </div>
                 ))
               )}
            </div>
          </div>

          {/* HEALTH PROFILE */}
          <div className="bg-white p-6 rounded-3xl border border-slate-200 shadow-sm">
            <h2 className="text-xs font-bold text-slate-400 uppercase tracking-widest mb-6 flex items-center gap-2">
              <User size={14} /> Health Profile
            </h2>
            <div className="space-y-6">
               {profileError && (
                 <div role="alert" className="text-sm text-red-600">
                   <p>{profileError}</p>
                   <button onClick={() => void refreshProfile()} className="mt-2 underline">Try again</button>
                 </div>
               )}
               <div>
                  <span className="text-xs font-bold text-slate-500 mb-3 block">Patient</span>
                  {profileLoading ? <p className="text-sm text-slate-400">Loading profile…</p> : (
                    <div className="space-y-1 text-sm text-slate-600">
                      <p>{patient?.name || "Profile unavailable"}</p>
                      {patient?.phone && <p>{patient.phone}</p>}
                      {patient?.abha_id && <p className="text-xs text-slate-400">ABHA ID: {patient.abha_id}</p>}
                    </div>
                  )}
               </div>
               <div className="h-px bg-slate-100"></div>
               <div>
                  <span className="text-xs font-bold text-slate-500 mb-3 block">Conditions &amp; Allergies</span>
                  <p className="text-sm text-slate-400">Condition and allergy data are not stored in this profile.</p>
               </div>
            </div>
          </div>
        </motion.div>

        {/* ================= COLUMN 2: MEDICAL TIMELINE (5 Cols) ================= */}
        <motion.div variants={itemVariants} className="lg:col-span-5 space-y-8">
          <div className="bg-gradient-to-br from-purple-600 to-indigo-700 p-1 rounded-3xl shadow-xl shadow-purple-200">
            <div className="bg-white/10 backdrop-blur-md p-6 rounded-[20px] text-white">
              <div className="flex items-center gap-3">
                <div className="bg-white/20 p-2 rounded-lg"><Sparkles size={20} className="text-yellow-300" /></div>
                <div>
                  <h2 className="text-lg font-bold">Clinical Timeline</h2>
                  <p className="text-xs text-purple-100 opacity-80">Organize information stated in your uploaded source documents.</p>
                </div>
              </div>
            </div>
          </div>

          <div className="min-h-[400px]">
            <div className="flex items-center justify-between gap-3 mb-6">
              <h2 className="text-xl font-bold text-slate-800 flex items-center gap-2">
                <div className="p-2 bg-blue-100 rounded-lg text-blue-600"><Activity size={20} /></div>
                Record Summary
              </h2>
              <button
                type="button"
                onClick={() => void handleAnalyzeRecords()}
                disabled={isAnalyzing || recordsLoading || records.length === 0}
                className="inline-flex items-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-bold text-white transition hover:bg-indigo-700 disabled:cursor-not-allowed disabled:opacity-50"
              >
                {isAnalyzing ? <Loader2 size={16} className="animate-spin" /> : <Sparkles size={16} />}
                {isAnalyzing ? "Analyzing…" : "Analyze records"}
              </button>
            </div>
            <div className="p-8 border-2 border-dashed border-slate-300 rounded-2xl text-center bg-white">
              {isAnalyzing ? (
                <div role="status" className="text-sm text-slate-500">
                  <Loader2 className="mx-auto mb-3 animate-spin text-indigo-600" size={28} />
                  Reading your stored records and requesting an AI summary…
                </div>
              ) : analysisError ? (
                <div role="alert" className="text-sm text-red-600">
                  <AlertTriangle className="mx-auto mb-3" size={28} />
                  {analysisError}
                </div>
              ) : analysis ? (
                <div className="text-left">
                  <p className="text-sm leading-6 text-slate-700">{analysis.analysis.overview}</p>
                  {analysis.analysis.events.length === 0 ? (
                    <p className="mt-5 text-sm text-slate-500">No dated events could be reliably identified in these records.</p>
                  ) : (
                    <ol className="relative mt-6 space-y-6 border-l-2 border-indigo-100 pl-6">
                      {analysis.analysis.events.map((event, index) => (
                        <li key={`${event.date || "undated"}-${event.title}-${index}`} className="relative">
                          <span className="absolute -left-[31px] top-1 h-3 w-3 rounded-full border-2 border-white bg-indigo-500 ring-2 ring-indigo-100" />
                          <p className="text-xs font-semibold uppercase tracking-wide text-indigo-600">{event.date || "Date not stated"}</p>
                          <div className="mt-1 flex flex-wrap items-center gap-2">
                            <h3 className="font-bold text-slate-800">{event.title}</h3>
                            <span className="rounded-full bg-slate-100 px-2 py-0.5 text-[10px] font-semibold uppercase text-slate-500">{event.type}</span>
                          </div>
                          <p className="mt-1 text-sm leading-6 text-slate-600">{event.summary}</p>
                          <p className="mt-2 text-xs text-slate-400">Source: {event.sources.join(", ")}</p>
                        </li>
                      ))}
                    </ol>
                  )}
                  {analysis.sources.length > 0 && (
                    <p className="mt-6 border-t border-slate-100 pt-3 text-xs text-slate-500">
                      Analyzed records: {analysis.sources.join(", ")}
                    </p>
                  )}
                </div>
              ) : records.length === 0 ? (
                <div>
                  <div className="bg-slate-100 p-4 rounded-full inline-block mb-3"><Activity className="text-slate-400" /></div>
                  <h3 className="font-bold text-slate-600">No records to analyze</h3>
                  <p className="text-sm text-slate-400 mt-1">Upload a PDF or TXT record to request an AI-generated summary.</p>
                </div>
              ) : (
                <div>
                  <div className="bg-slate-100 p-4 rounded-full inline-block mb-3"><Activity className="text-slate-400" /></div>
                  <h3 className="font-bold text-slate-600">Your records are ready</h3>
                  <p className="text-sm text-slate-400 mt-1">Select “Analyze records” to request a summary based on their contents.</p>
                </div>
              )}
            </div>
            <p className="mt-3 text-xs text-slate-400">Your stored documents are sent to Google Gemini for this request. The generated summary is AI-produced; verify it against the original records and do not use it as medical advice.</p>
          </div>
        </motion.div>

        {/* ================= COLUMN 3: MEDICINE CABINET ================= */}
        <motion.div variants={itemVariants} className="lg:col-span-4 space-y-6">
           <h2 className="text-xl font-bold text-slate-800 flex items-center gap-2 mb-6">
              <div className="p-2 bg-purple-100 rounded-lg text-purple-600"><Clock size={20} /></div>
              Medicine Cabinet
           </h2>
           <div className="bg-white p-1 rounded-2xl border border-slate-200 shadow-sm">
             <div className="p-4 border-b border-slate-100">
                <h3 className="text-xs font-bold text-slate-500 uppercase tracking-wide">Set New Reminder</h3>
             </div>
             <form onSubmit={handleAddReminder} className="p-4 space-y-3">
                <input 
                  type="text" 
                  placeholder="Medicine Name (e.g. Metformin)" 
                  value={newMedName}
                  onChange={(e) => setNewMedName(e.target.value)}
                  className="w-full text-sm p-3 bg-slate-50 border border-slate-200 rounded-xl focus:outline-none focus:ring-2 focus:ring-purple-500 focus:bg-white transition-all font-medium placeholder:font-normal"
                />
                <div className="flex gap-2">
                   <div className="relative flex-1">
                     <Clock size={16} className="absolute left-3 top-3 text-slate-400" />
                     <input 
                       type="time" 
                       value={newMedTime}
                       onChange={(e) => setNewMedTime(e.target.value)}
                       className="w-full text-sm pl-10 p-3 bg-slate-50 border border-slate-200 rounded-xl focus:outline-none focus:ring-2 focus:ring-purple-500 focus:bg-white transition-all font-medium"
                     />
                   </div>
                   <motion.button whileHover={{ scale: 1.05 }} whileTap={{ scale: 0.95 }} type="submit" className="bg-purple-600 hover:bg-purple-700 text-white p-3 rounded-xl shadow-lg shadow-purple-200 transition-all flex items-center justify-center aspect-square"><Plus size={20} /></motion.button>
                </div>
             </form>
           </div>

           <div className="space-y-3">
              <div className="flex justify-between items-end px-1">
                <h3 className="text-xs font-bold text-slate-400 uppercase tracking-widest">Active Schedules</h3>
                <span className="text-xs font-bold bg-slate-100 text-slate-500 px-2 py-0.5 rounded-full">{reminders.filter(r => r.active).length} Active</span>
              </div>
              <div className="space-y-3 max-h-[500px] overflow-y-auto pr-1 custom-scrollbar">
                <AnimatePresence initial={false} mode="popLayout">
                  {reminders.length === 0 && (
                    <motion.div initial={{opacity:0}} animate={{opacity:1}} className="text-center p-8 border-2 border-dashed border-slate-200 rounded-2xl bg-slate-50/50">
                       <BellOff className="mx-auto text-slate-300 mb-2" />
                       <p className="text-slate-400 text-sm font-medium">No active reminders</p>
                    </motion.div>
                  )}
                  {reminders.map(reminder => (
                     <motion.div 
                       layout initial={{ opacity: 0, scale: 0.9 }} animate={{ opacity: 1, scale: 1 }} exit={{ opacity: 0, scale: 0.9, transition: { duration: 0.2 } }} key={reminder.id} 
                       className={`group p-4 rounded-2xl border transition-all duration-300 relative overflow-hidden ${reminder.active ? 'bg-white border-slate-200 shadow-sm hover:shadow-md hover:border-purple-200' : 'bg-slate-50 border-slate-100 opacity-60'}`}
                     >
                        {reminder.active && <div className="absolute left-0 top-0 bottom-0 w-1 bg-purple-500"></div>}
                        <div className="flex items-center justify-between">
                           <div className="flex items-center gap-4">
                              <div 
                                onClick={() => toggleReminder(reminder.id)}
                                className={`cursor-pointer h-10 w-10 rounded-xl flex items-center justify-center transition-colors ${reminder.active ? 'bg-purple-50 text-purple-600' : 'bg-slate-200 text-slate-400'}`}
                              >
                                 {reminder.active ? <Bell size={18} className="fill-current" /> : <BellOff size={18} />}
                              </div>
                              <div>
                                 <p className={`font-bold text-sm ${reminder.active ? 'text-slate-800' : 'text-slate-500 line-through'}`}>{reminder.medicine}</p>
                                 <div className="flex items-center gap-2 text-xs font-medium text-slate-500 mt-0.5">
                                    <Clock size={12} /><span>{reminder.time}</span>
                                    <span className="w-1 h-1 rounded-full bg-slate-300"></span><span className="text-slate-400">{reminder.days.join(", ")}</span>
                                 </div>
                              </div>
                           </div>
                           <motion.button whileHover={{ scale: 1.1, color: "#EF4444" }} whileTap={{ scale: 0.9 }} onClick={() => deleteReminder(reminder.id)} className="text-slate-300 p-2 rounded-lg hover:bg-red-50 transition-colors opacity-0 group-hover:opacity-100"><Trash2 size={16} /></motion.button>
                        </div>
                     </motion.div>
                  ))}
                </AnimatePresence>
              </div>
           </div>
        </motion.div>
      </motion.div>
    </div>
  );
}
