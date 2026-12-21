import { TableColumn } from "@/services/types";

export type ImportStep = "upload" | "map" | "importing";

export interface FileValidationResult {
  isValid: boolean;
  error?: string;
}
