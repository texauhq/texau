import React, { useState } from 'react';
import { Input } from "@repo/design-system/components/ui/input";
import { Textarea } from "@repo/design-system/components/ui/textarea";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@repo/design-system/components/ui/select";

export const Setup = () => {
    const [emailName, setEmailName] = useState('');
    const [subject, setSubject] = useState('');
    const [body, setBody] = useState('');
    const [messageType, setMessageType] = useState('New email thread');

    return (
        <div className="p-4 h-full overflow-y-auto">
            {/* Left Column */}
            <div className="w-full flex flex-col gap-4">
                <div className='flex w-full gap-2'>
                    <div className="w-full">
                        <label className="text-xs font-semibold text-foreground ">
                            Email Name
                        </label>
                        <Input
                            placeholder="New email"
                            value={emailName}
                            onChange={(e) => setEmailName(e.target.value)}
                            className="w-full"
                        />
                    </div>
                    {/* Message Type */}
                    <div className="w-full">
                        <label className="text-xs font-semibold text-foreground mb-1">
                            Message Type
                        </label>
                        <Select value={messageType} onValueChange={setMessageType}>
                            <SelectTrigger className="w-full">
                                <SelectValue placeholder="Select message type" />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem value="New email thread">New email thread</SelectItem>
                                <SelectItem value="Reply to existing">Reply to existing</SelectItem>
                                <SelectItem value="Follow-up">Follow-up</SelectItem>
                                <SelectItem value="Cold outreach">Cold outreach</SelectItem>
                            </SelectContent>
                        </Select>
                    </div>
                </div>

                {/* Subject */}
                <div className="w-full">
                    <label className="text-xs font-semibold text-foreground ">
                        Subject
                    </label>
                    <Textarea
                        value={subject}
                        onChange={(e) => setSubject(e.target.value)}
                        placeholder="Enter subject text, type / for commands"
                        className='p-0 border-b-none resize-none'
                        textareaClassName="min-h-[28px] resize-none rounded-t-md rounded-b-none"
                    />
                    <div className='border border-t-none rounded-b-md border-border px-2 h-8 bg-muted'>
                        <span className="text-xs font-light text-foreground"> Type <span className=" bg-border px-1 text-xs text-foreground font-medium rounded-xs">/</span> to insert column</span>
                    </div>
                </div>

                {/* Body */}
                <div className="w-full">
                    <label className="text-xs font-semibold text-foreground">
                        Body
                    </label>
                    <Textarea
                        value={body}
                        onChange={(e) => setBody(e.target.value)}
                        placeholder="Enter body text, type / for commands"
                        className='p-0 border-b-none resize-none'
                        textareaClassName="min-h-[100px] resize-none rounded-t-md rounded-b-none"
                    />
                    <div className='border border-t-none rounded-b-md border-border px-2 h-8 bg-muted'>
                        <span className="text-xs font-light text-foreground"> Type <span className=" bg-border px-1 text-xs text-foreground font-medium rounded-xs">/</span> to insert column</span>
                    </div>
                </div>
            </div>
        </div>
    );
};
