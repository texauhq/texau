import { Dialog, DialogContent } from "@repo/design-system/components/ui/dialog";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@repo/design-system/components/ui/tabs";
import { MessageCircleMore } from "lucide-react";
import { Setup } from "./Setup";
import { Preview } from "./Preview";
import { Button } from "@repo/design-system/components/ui/button";

interface MessageGeneratorProps {
    isOpen: boolean;
    onClose: () => void;
}

export const MessageGenerator = ({ isOpen, onClose }: MessageGeneratorProps) => {
    return (
        <Dialog open={isOpen} onOpenChange={onClose}>
            <DialogContent className="sm:max-w-[600px] p-0">
                <div >
                    {/* Header */}
                    <div className="flex items-center gap-1 mb-4 px-4 pt-4">
                        <div className='flex items-center justify-center'><MessageCircleMore color='var(--muted-foreground)' size={16} /></div>
                        <div className="text-base font-semibold text-foreground">Message</div>
                    </div>
                    <div className="mb-3 px-4">
                        <label className="block text-xs font-semibold text-foreground mb-1">
                            Action
                        </label>
                        <label className="block text-xs font-light text-foreground ">
                            Draft messages using AI and conditional logic to send to your sequencer.
                        </label>
                    </div>
                    <div className="w-full bg-muted ">
                        <Tabs defaultValue="setup" className="flex flex-col gap-0 " >
                            <div className="border-t border-b border-border">
                                <TabsList className="grid grid-cols-2 p-0 rounded-none bg-muted">
                                    <TabsTrigger value="setup" className="rounded-b-none border-b-none shadow-none">Setup</TabsTrigger>
                                    <TabsTrigger value="preview" className="rounded-b-none shadow-none">Preview</TabsTrigger>
                                </TabsList>
                            </div>
                            <TabsContent value="setup" className="bg-background h-96">
                                <Setup />
                            </TabsContent>
                            <TabsContent value="preview" className="bg-background h-96">
                                <Preview />
                            </TabsContent>
                        </Tabs>
                    </div>
                    {/* Action Buttons */}
                    <div className="flex gap-2 w-[100px] mt-4 px-4 pb-4">
                        <Button
                            size="default"
                            onClick={() => { }}
                            className="flex-1 py-2"
                        >
                            Save
                        </Button>
                    </div>
                </div>
            </DialogContent>
        </Dialog>
    );
};