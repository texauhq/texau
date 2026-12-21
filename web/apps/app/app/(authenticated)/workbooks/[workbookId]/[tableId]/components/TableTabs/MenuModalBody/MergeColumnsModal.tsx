import { Button } from "@repo/design-system/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@repo/design-system/components/ui/dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@repo/design-system/components/ui/select";
import { Textarea } from "@repo/design-system/components/ui/textarea";
import { Copy, Type, Hash, Calendar, Menu, Trash, Wand, Plus } from "lucide-react";
import { useState } from "react";
import { dataTypeOptions } from "../constants";

interface MergeColumnsModalProps {
    isOpen: boolean;
    onClose: () => void;
}

export const MergeColumnsModal = ({ isOpen, onClose }: MergeColumnsModalProps) => {
    const [dataType, setDataType] = useState('text');
    const [firstTry, setFirstTry] = useState('');
    const [secondTry, setSecondTry] = useState('');
    return (
        <Dialog open={isOpen} onOpenChange={onClose}>
            <DialogContent aria-describedby={undefined} className="sm:max-w-[700px] p-0">
                <div className="flex items-center gap-1  px-4 pt-4">
                    <div className='flex items-center justify-center'><Copy color='var(--muted-foreground)' size={16} /></div>
                    <DialogTitle className="text-base">Merge Columns</DialogTitle>
                </div>
                <div className="px-4 ">
                    <div className="w-full">
                        <label className="text-xs font-semibold text-foreground">Data type</label>
                    </div>
                    <div className="w-full">
                        <Select value={dataType} onValueChange={setDataType}>
                            <SelectTrigger className="w-full">
                                <SelectValue placeholder="Select data type" />
                            </SelectTrigger>
                            <SelectContent>
                                {dataTypeOptions.map((option) => (
                                    <SelectItem key={option.value} value={option.value}>
                                        <div className="flex items-center gap-2">
                                            <option.icon className="w-4 h-4" />
                                            <span>{option.label}</span>
                                        </div>
                                    </SelectItem>
                                ))}
                            </SelectContent>
                        </Select>
                    </div>
                </div>
                <div className="px-4 ">
                    <div className=" flex flex-col w-full">
                        <div className="flex items-center justify-between">
                            <label className="flex items-center gap-2 mb-1 ">
                                <Menu className="w-4 h-4" />
                                <span className="text-xs font-semibold text-foreground">First Try</span>
                            </label>
                            <div className="cursor-pointer mt-[-4px]" onClick={() => setFirstTry('')}>
                                <Trash className="w-4 h-4" color='var(--muted-foreground)' />
                            </div>
                        </div>
                        <Textarea
                            value={firstTry}
                            onChange={(e) => setFirstTry(e.target.value)}
                            placeholder='"Hello" + {{First Name}}'
                            className='p-0 border-b-none resize-none'
                            textareaClassName="min-h-[28px] resize-none rounded-t-md rounded-b-none"
                        />
                        <div className='flex justify-between items-center border border-t-none rounded-b-md border-border px-2 h-8 bg-muted'>
                            <span className="text-xs font-light text-foreground"> Type <span className=" bg-border px-1 text-xs text-foreground font-medium rounded-xs">/</span> to insert column</span>
                            <div className="flex items-center gap-2 bg-border px-2 py-1 rounded-md">
                                <Wand className="w-4 h-4" color='var(--muted-foreground)' />
                                <span className="text-xs text-foreground font-light">Use AI</span>
                            </div>
                        </div>
                    </div>

                </div>
                <div className="px-4 ">
                    <div className=" flex flex-col w-full">
                        <div className="flex items-center justify-between">
                            <label className="flex items-center gap-2 mb-1 ">
                                <Menu className="w-4 h-4" />
                                <span className="text-xs font-semibold text-foreground">Second Try</span>
                            </label>
                            <div className="cursor-pointer mt-[-4px]" onClick={() => setSecondTry('')}>
                                <Trash className="w-4 h-4" color='var(--muted-foreground)' />
                            </div>
                        </div>
                        <Textarea
                            value={secondTry}
                            onChange={(e) => setSecondTry(e.target.value)}
                            placeholder='"Hello" + {{First Name}}'
                            className='p-0 border-b-none resize-none'
                            textareaClassName="min-h-[28px] resize-none rounded-t-md rounded-b-none"
                        />
                        <div className='flex justify-between items-center border border-t-none rounded-b-md border-border px-2 h-8 bg-muted'>
                            <span className="text-xs font-light text-foreground"> Type <span className=" bg-border px-1 text-xs text-foreground font-medium rounded-xs">/</span> to insert column</span>
                            <div className="flex items-center gap-2 bg-border px-2 py-1 cursor-pointer rounded-md" onClick={() => { }}>
                                <Wand className="w-4 h-4" color='var(--muted-foreground)' />
                                <span className="text-xs text-foreground font-light">Use AI</span>
                            </div>
                        </div>
                    </div>

                </div>
                <div className="px-4  w-full">
                    <Button className="w-full" variant="outline" size="default" onClick={() => { }}>
                        <Plus className="w-4 h-4" />
                        <span className="text-xs text-foreground font-semibold">Add Column</span>
                    </Button>
                </div>
                <div className="px-4 mb-4">
                    <Button size="default" onClick={() => { }}>Save</Button>
                </div>
            </DialogContent>
        </Dialog>
    );
};