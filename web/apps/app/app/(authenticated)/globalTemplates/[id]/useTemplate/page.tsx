'use client'

import { useEffect, useRef, useState } from 'react'
import { useParams, useRouter } from 'next/navigation'
import { useSelector } from 'react-redux'
import { Loader2 } from 'lucide-react'
import { toast } from '@repo/design-system/components/ui/sonner'
import { useTemplateApi } from '@/services/useTemplateApi'
import { selectActiveWorkspace } from '@/store/selectors/index'

export default function UseTemplatePage() {
    const params = useParams()
    const router = useRouter()
    const id = typeof params.id === 'string' ? params.id : ''
    const activeWorkspace = useSelector(selectActiveWorkspace)
    const { cloneTemplate, isAuthReady } = useTemplateApi()
    const startedRef = useRef(false)
    const mountedRef = useRef(true)
    const cloneTemplateRef = useRef(cloneTemplate)
    cloneTemplateRef.current = cloneTemplate
    const routerRef = useRef(router)
    routerRef.current = router
    const [error, setError] = useState<string | null>(null)

    useEffect(() => {
        mountedRef.current = true
        return () => {
            mountedRef.current = false
        }
    }, [])

    useEffect(() => {
        if (!id) {
            setError('Template not found')
            return
        }
        if (isAuthReady && !activeWorkspace?.id) {
            setError('No active workspace selected')
            return
        }
        if (!activeWorkspace?.id || !isAuthReady || startedRef.current) return
        startedRef.current = true
        void cloneTemplateRef.current(id, { workspaceId: activeWorkspace.id })
            .then((response) => {
                if (!mountedRef.current) return
                if (response?.workbook_id && response?.table_instance_id) {
                    routerRef.current.replace(`/workbooks/${response.workbook_id}/${response.table_instance_id}`)
                } else if (response?.workbook_id) {
                    routerRef.current.replace(`/workbooks/${response.workbook_id}`)
                } else if (response?.table_instance_id) {
                    routerRef.current.replace(`/workbooks/open/${response.table_instance_id}`)
                } else {
                    routerRef.current.replace('/workbooks')
                }
            })
            .catch(() => {
                if (!mountedRef.current) return
                setError('Failed to create workbook from template')
                toast.error('Failed to create workbook from template')
            })
    }, [id, activeWorkspace?.id, isAuthReady])

    if (error) {
        return (
            <div className="flex min-h-[40vh] flex-col items-center justify-center gap-2 p-6 text-center">
                <p className="text-sm text-destructive">{error}</p>
                <button
                    type="button"
                    className="text-sm underline"
                    onClick={() => router.replace('/globalTemplates')}
                >
                    Back to templates
                </button>
            </div>
        )
    }

    return (
        <div className="flex min-h-[40vh] items-center justify-center gap-2 p-6 text-sm text-muted-foreground">
            <Loader2 className="size-4 animate-spin" />
            <span>Creating workbook from template…</span>
        </div>
    )
}
