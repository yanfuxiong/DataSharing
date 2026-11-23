package filedrop

import (
	"fmt"
	"log"
	"path/filepath"
	rtkCommon "rtk-cross-share/client/common"
	rtkPlatform "rtk-cross-share/client/platform"
	rtkMisc "rtk-cross-share/misc"
	"strings"
)

func init() {
	rtkPlatform.SetGetFilesCacheSendCountCallback(GetFilesTransferDataSendCacheCount)
	rtkPlatform.SetGoCancelFileTransCallback(CancelFileTransfer)
}

func CancelFileTransfer(id, ipAddr string, timestamp uint64) {
	fileDropDataMutex.Lock()
	defer fileDropDataMutex.Unlock()

	if cacheData, ok := filesDataCacheMap[id]; ok {
		if len(cacheData.filesTransferDataQueue) == 0 {
			log.Printf("[%s] ID:[%s] Not fount cache map data\n\n", rtkMisc.GetFuncInfo(), id)
			return
		}

		isGetRecord := false
		for i, itemCacheValue := range cacheData.filesTransferDataQueue {
			if itemCacheValue.TimeStamp == timestamp {
				isGetRecord = true
				if itemCacheValue.IsInProgress {
					if itemCacheValue.cancelFn != nil {
						if itemCacheValue.FileTransDirection == FilesTransfer_As_Src {
							itemCacheValue.cancelFn(rtkCommon.FileTransSrcGuiCancel)
						} else {
							itemCacheValue.cancelFn(rtkCommon.FileTransDstGuiCancel)
						}
						itemCacheValue.cancelFn = nil
						cacheData.filesTransferDataQueue[i] = itemCacheValue
						filesDataCacheMap[id] = cacheData
						log.Printf("[%s] ID:[%s],IP:[%s] timestamp:[%d] CancelFileTransfer success by platform GUI!", rtkMisc.GetFuncInfo(), id, ipAddr, timestamp)
					} else {
						log.Printf("[%s] ID:[%s] Not fount cancelFn from cache map data\n\n", rtkMisc.GetFuncInfo(), id)
					}
				} else {
					if queue, asSrc, bOk := RemoveItemFromCacheQueue(cacheData.filesTransferDataQueue, timestamp); bOk {
						cacheData.filesTransferDataQueue = queue
						filesDataCacheMap[id] = cacheData

						log.Printf("[%s] ID:[%s],IP:[%s] timestamp:[%d] CancelFileTransfer Remove cache data success by platform GUI!", rtkMisc.GetFuncInfo(), id, ipAddr, timestamp)
						if callbackSendCancelFileTransferMsgToPeer != nil {
							callbackSendCancelFileTransferMsgToPeer(id, ipAddr, timestamp, asSrc)
						} else {
							log.Println("callbackSendCancelFileTransferMsgToPeer is null!")
						}
					} else {
						log.Printf("[%s] ID:[%s],IP:[%s], timestamp:[%d] Not fount from cache map data! ", rtkMisc.GetFuncInfo(), id, ipAddr, timestamp)
					}
				}
			}
		}
		if !isGetRecord {
			log.Printf("[%s] ID:[%s],IP:[%s], timestamp:[%d] Not fount from cache map data! ", rtkMisc.GetFuncInfo(), id, ipAddr, timestamp)
		}
	} else {
		log.Printf("[%s] ID:[%s],IP:[%s] Not fount cache map data!\n\n", rtkMisc.GetFuncInfo(), id, ipAddr)
	}
}

// Used when the other end is exception or cancellation
func IsCancelFileTransInProgress(id string, timestamp uint64, errCode rtkMisc.CrossShareErr) bool {
	fileDropDataMutex.Lock()
	defer fileDropDataMutex.Unlock()

	if cacheData, ok := filesDataCacheMap[id]; ok {
		if len(cacheData.filesTransferDataQueue) > 0 {
			for i, itemCacheValue := range cacheData.filesTransferDataQueue {
				if itemCacheValue.TimeStamp == timestamp {
					if itemCacheValue.cancelFn != nil {
						if itemCacheValue.FileTransDirection == FilesTransfer_As_Src {
							if errCode == rtkMisc.ERR_BIZ_FD_DST_COPY_FILE_CANCEL_GUI {
								itemCacheValue.cancelFn(rtkCommon.FileTransSrcGuiCancel)
							} else {
								itemCacheValue.cancelFn(rtkCommon.FileTransSrcCancel)
							}
						} else {
							if errCode == rtkMisc.ERR_BIZ_FD_SRC_COPY_FILE_CANCEL_GUI {
								itemCacheValue.cancelFn(rtkCommon.FileTransDstGuiCancel)
							} else {
								itemCacheValue.cancelFn(rtkCommon.FileTransDstCancel)
							}
						}
						itemCacheValue.cancelFn = nil
						cacheData.filesTransferDataQueue[i] = itemCacheValue
						filesDataCacheMap[id] = cacheData
						return true
					}
				}
			}
		} else {
			log.Printf("[%s] ID:[%s] Not fount cache map data\n\n", rtkMisc.GetFuncInfo(), id)
		}
	}
	return false
}

func SetFilesDataToCacheAsSrc(id string) (uint64, int) {
	return setFilesDataToCache(id, true)
}

func SetFilesDataToCacheAsDst(id string) (uint64, int) {
	return setFilesDataToCache(id, false)
}

func setFilesDataToCache(id string, isSrc bool) (uint64, int) {
	fileDropDataMutex.Lock()
	defer fileDropDataMutex.Unlock()

	filesDataItem, ok := fileDropDataMap[id]
	if !ok {
		log.Printf("[%s], ID[%s] Not fount file data", rtkMisc.GetFuncInfo(), id)
		return 0, 0
	}

	directType := FilesTransferDirectionType(FilesTransfer_As_Dst)
	if isSrc {
		directType = FilesTransfer_As_Src
	}
	cacheData, exist := filesDataCacheMap[id]
	if !exist {
		filesDataCacheMap[id] = filesDataTransferCache{
			filesTransferDataQueue: []FilesTransferDataItem{FilesTransferDataItem{
				FileDropData:                filesDataItem,
				FileTransDirection:          directType,
				InterruptSrcFileName:        "",
				InterruptDstFileName:        "",
				InterruptDstFullPath:        "",
				InterruptFileOffSet:         0,
				InterruptLastErrCode:        rtkMisc.SUCCESS,
				RecoverFileTransTimerCancel: nil,
			}},
		}
	} else {
		cacheData.filesTransferDataQueue = append(cacheData.filesTransferDataQueue, FilesTransferDataItem{
			FileDropData:                filesDataItem,
			FileTransDirection:          directType,
			InterruptSrcFileName:        "",
			InterruptDstFileName:        "",
			InterruptDstFullPath:        "",
			InterruptFileOffSet:         0,
			InterruptLastErrCode:        rtkMisc.SUCCESS,
			RecoverFileTransTimerCancel: nil,
		})

		filesDataCacheMap[id] = cacheData
	}

	return filesDataItem.TimeStamp, len(cacheData.filesTransferDataQueue)
}

func GetFilesTransferDataItem(id string) *FilesTransferDataItem {
	fileDropDataMutex.RLock()
	defer fileDropDataMutex.RUnlock()
	if cacheData, ok := filesDataCacheMap[id]; ok {
		if len(cacheData.filesTransferDataQueue) == 0 {
			return nil
		}
		return &FilesTransferDataItem{
			FileDropData: FileDropData{
				SrcFileList:   cacheData.filesTransferDataQueue[0].SrcFileList,
				ActionType:    cacheData.filesTransferDataQueue[0].ActionType,
				TimeStamp:     cacheData.filesTransferDataQueue[0].TimeStamp,
				FolderList:    cacheData.filesTransferDataQueue[0].FolderList,
				TotalDescribe: cacheData.filesTransferDataQueue[0].TotalDescribe,
				TotalSize:     cacheData.filesTransferDataQueue[0].TotalSize,
				DstFilePath:   cacheData.filesTransferDataQueue[0].DstFilePath,
				Cmd:           cacheData.filesTransferDataQueue[0].Cmd,
				DstFileList:   cacheData.filesTransferDataQueue[0].DstFileList,
			},
			FileTransDirection: cacheData.filesTransferDataQueue[0].FileTransDirection,
		}
	}
	log.Printf("[%s] ID:[%s] Not fount cache map data\n\n", rtkMisc.GetFuncInfo(), id)
	return nil
}

func SetFilesTransferDataItemStart(id string, timestamp uint64) *FilesTransferDataItem {
	fileDropDataMutex.Lock()
	defer fileDropDataMutex.Unlock()
	if cacheData, ok := filesDataCacheMap[id]; ok {
		for i, itemCacheValue := range cacheData.filesTransferDataQueue {
			if !itemCacheValue.IsInProgress && (itemCacheValue.TimeStamp == timestamp || timestamp == 0) {
				itemCacheValue.IsInProgress = true
				cacheData.filesTransferDataQueue[i] = itemCacheValue
				filesDataCacheMap[id] = cacheData // update isInProgress state

				return &FilesTransferDataItem{
					FileDropData: FileDropData{
						SrcFileList:   itemCacheValue.SrcFileList,
						ActionType:    itemCacheValue.ActionType,
						TimeStamp:     itemCacheValue.TimeStamp,
						FolderList:    itemCacheValue.FolderList,
						SrcRootPath:   itemCacheValue.SrcRootPath,
						TotalDescribe: itemCacheValue.TotalDescribe,
						TotalSize:     itemCacheValue.TotalSize,
						DstFilePath:   itemCacheValue.DstFilePath,
						Cmd:           itemCacheValue.Cmd,
						DstFileList:   itemCacheValue.DstFileList,
					},
					FileTransDirection: itemCacheValue.FileTransDirection,
				}
			}
		}
	}

	if timestamp > 0 {
		log.Printf("[%s] ID:[%s]  timestamp:[%d] Not fount cache map data\n\n", rtkMisc.GetFuncInfo(), id, timestamp)
	}
	return nil
}

func SetFilesCacheItemEnd(id string, timestamp uint64) {
	fileDropDataMutex.Lock()
	defer fileDropDataMutex.Unlock()
	if cacheData, ok := filesDataCacheMap[id]; ok {
		nItemCount := len(cacheData.filesTransferDataQueue)
		if nItemCount > 0 {
			if cacheData.filesTransferDataQueue, _, ok = RemoveItemFromCacheQueue(cacheData.filesTransferDataQueue, timestamp); !ok {
				log.Printf("[%s] ID:[%s] Not fount cache map data, Item id:[%d]\n\n", rtkMisc.GetFuncInfo(), id, timestamp)
				return
			}
			if nItemCount == 1 && ok {
				log.Printf("[%s] ID:[%s] compelete a files cache item, id:[%d], all files cache data done! \n\n", rtkMisc.GetFuncInfo(), id, timestamp)
			} else {
				log.Printf("[%s] ID:[%s] compelete a files cache item, id:[%d], still %d records left", rtkMisc.GetFuncInfo(), id, timestamp, nItemCount-1)
			}
			filesDataCacheMap[id] = cacheData
			ClearFileDropData(id, timestamp)
		} else {
			log.Printf("[%s] ID:[%s] Not fount cache map data\n\n", rtkMisc.GetFuncInfo(), id)
		}
	} else {
		log.Printf("[%s] ID:[%s] Not fount cache map data\n\n", rtkMisc.GetFuncInfo(), id)
	}
}

func GetFilesTransferDataCacheCount(id string) int {
	fileDropDataMutex.RLock()
	defer fileDropDataMutex.RUnlock()
	if cacheData, ok := filesDataCacheMap[id]; ok {
		return len(cacheData.filesTransferDataQueue)
	} else {
		log.Printf("[%s] ID:[%s] Not fount cache map data\n\n", rtkMisc.GetFuncInfo(), id)
	}
	return 0
}

func GetFilesTransferDataSendCacheCount(id string) int {
	fileDropDataMutex.RLock()
	defer fileDropDataMutex.RUnlock()
	nSendCount := int(0)
	if cacheData, ok := filesDataCacheMap[id]; ok {
		for _, value := range cacheData.filesTransferDataQueue {
			if value.FileTransDirection == FilesTransfer_As_Src {
				nSendCount++
			}
		}
	}
	return nSendCount
}

func SetCancelFileTransferFunc(id string, timeStamp uint64, fn func(rtkCommon.CancelBusinessSource)) {
	fileDropDataMutex.Lock()
	defer fileDropDataMutex.Unlock()

	if cacheData, ok := filesDataCacheMap[id]; ok {
		for i, fileDataItem := range cacheData.filesTransferDataQueue {
			if fileDataItem.TimeStamp == timeStamp {
				fileDataItem.cancelFn = fn
				cacheData.filesTransferDataQueue[i] = fileDataItem
				filesDataCacheMap[id] = cacheData
				return
			}
		}
	} else {
		log.Printf("[%s] ID:[%s] Not fount cache map data\n\n", rtkMisc.GetFuncInfo(), id)
	}
}

func SetFilesTransferDataInterrupt(id, srcFileName, dstFileName, dstFullName string, timestamp uint64, offset int64, errCode rtkMisc.CrossShareErr) bool {
	fileDropDataMutex.Lock()
	defer fileDropDataMutex.Unlock()
	if cacheData, ok := filesDataCacheMap[id]; ok {
		for i, fileDataItem := range cacheData.filesTransferDataQueue {
			if fileDataItem.TimeStamp == timestamp {
				cacheData.filesTransferDataQueue[i].InterruptSrcFileName = srcFileName
				cacheData.filesTransferDataQueue[i].InterruptDstFileName = dstFileName
				cacheData.filesTransferDataQueue[i].InterruptDstFullPath = dstFullName
				cacheData.filesTransferDataQueue[i].InterruptFileOffSet = offset
				cacheData.filesTransferDataQueue[i].InterruptLastErrCode = errCode
				filesDataCacheMap[id] = cacheData
				log.Printf("[%s] ID:[%s] timestamp:[%d] Set interrupt info srcfileName:[%s] offset:[%d] success!", rtkMisc.GetFuncInfo(), id, timestamp, srcFileName, offset)
				return true
			}
		}
	}
	return false
}

func IsFileTransInProgress(id string, timestamp uint64) bool {
	fileDropDataMutex.RLock()
	defer fileDropDataMutex.RUnlock()
	if cacheData, ok := filesDataCacheMap[id]; ok {
		if len(cacheData.filesTransferDataQueue) > 0 {
			if cacheData.filesTransferDataQueue[0].TimeStamp == timestamp {
				return true
			}
		} else {
			log.Printf("[%s] ID:[%s] Not fount cache map data\n\n", rtkMisc.GetFuncInfo(), id)
		}
	}

	return false
}

func CancelFileTransFromCacheMap(id string, timestamp uint64) bool {
	fileDropDataMutex.Lock()
	defer fileDropDataMutex.Unlock()
	if cacheData, ok := filesDataCacheMap[id]; ok {
		for _, fileDataItem := range cacheData.filesTransferDataQueue {
			if !fileDataItem.isInProgress && fileDataItem.TimeStamp == timestamp {
				if cacheData.filesTransferDataQueue, _, ok = RemoveItemFromCacheQueue(cacheData.filesTransferDataQueue, timestamp); ok {
					filesDataCacheMap[id] = cacheData
					log.Printf("[%s] ID:[%s] timestamp:[%d] CancelFileTransfer success from cache map data!", rtkMisc.GetFuncInfo(), id, timestamp)
					return true
				}
			}
		}
	}
	return false
}

func RemoveItemFromCacheQueue(slice []FilesTransferDataItem, timestamp uint64) ([]FilesTransferDataItem, bool, bool) {
	tmpSlice := make([]FilesTransferDataItem, 0)
	ok := false
	asSrc := false
	for _, val := range slice {
		if val.TimeStamp == timestamp {
			ok = true
			if val.FileTransDirection == FilesTransfer_As_Src {
				asSrc = true
			}
		} else {
			tmpSlice = append(tmpSlice, val)
		}
	}
	return tmpSlice, asSrc, ok
}

func GetTargetDstPathName(id, dstFullPath, dstFileName string) (string, string) {
	index := uint(0)
	var dstPath string

	for {
		if index == 0 {
			dstPath = dstFullPath
		} else {
			dstPath = addSuffixBeforeExt(dstFullPath, fmt.Sprintf(" (%d)", index))
		}
		if !rtkMisc.FileExists(dstPath) && !fileExistInCache(id, dstPath) {
			if index == 0 {
				return dstPath, dstFileName
			} else {
				return dstPath, addSuffixBeforeExt(dstFileName, fmt.Sprintf(" (%d)", index))
			}

		}
		index++
	}
}

func addSuffixBeforeExt(path, suffix string) string {
	ext := filepath.Ext(path)
	name := strings.TrimSuffix(path, ext)
	return fmt.Sprintf("%s%s%s", name, suffix, ext)
}

func fileExistInCache(id, filePath string) bool {
	fileDropDataMutex.RLock()
	defer fileDropDataMutex.RUnlock()

	if cacheData, ok := filesDataCacheMap[id]; ok {
		for _, cacheValue := range cacheData.filesTransferDataQueue {
			for _, fileInfo := range cacheValue.DstFileList {
				if filePath == fileInfo.FilePath {
					return true
				}
			}
		}
	}

	return false
}

func folderExistInCache(id, folder string) bool {
	fileDropDataMutex.RLock()
	defer fileDropDataMutex.RUnlock()

	if cacheData, ok := filesDataCacheMap[id]; ok {
		for _, cacheValue := range cacheData.filesTransferDataQueue {
			for _, cacheFolder := range cacheValue.FolderList {
				path := strings.Trim(rtkMisc.AdaptationPath(cacheFolder), string(filepath.Separator))
				if isSingleLevelDir(path) && path == folder {
					//log.Printf("[%s] folder:[%s] exist in cache!", rtkMisc.GetFuncInfo(), folder)
					return true
				}
			}
		}
	}

	return false
}

func GetTargetFileList(id, downloadPath string, fileList []rtkCommon.FileInfo, folderList []string) ([]rtkCommon.FileInfo, []string) {
	targetFileList := fileList
	targetFolderList := folderList

	for _, path := range folderList {
		path = rtkMisc.AdaptationPath(path)
		if isSingleLevelDir(path) {
			path = strings.Trim(path, string(filepath.Separator))
			targetFolder := getTargetFolder(id, downloadPath, path)
			if targetFolder != path {
				targetFileList, targetFolderList = replaceFileListFirstFolder(targetFileList, targetFolderList, path, targetFolder)
			}
		}
	}

	return targetFileList, targetFolderList
}

func replaceFileListFirstFolder(fileList []rtkCommon.FileInfo, folderList []string, oldFolder, targetFolder string) ([]rtkCommon.FileInfo, []string) {
	targetFileList := make([]rtkCommon.FileInfo, 0)
	targetFolderList := make([]string, 0)

	for _, folder := range folderList {
		path := rtkMisc.AdaptationPath(folder)
		targetFolderList = append(targetFolderList, replaceFirstLevelPath(path, oldFolder, targetFolder))
	}

	for _, fileInfo := range fileList {
		targetFileList = append(targetFileList, rtkCommon.FileInfo{
			FileSize_: rtkCommon.FileSize{
				SizeHigh: fileInfo.FileSize_.SizeHigh,
				SizeLow:  fileInfo.FileSize_.SizeLow,
			},
			FilePath: "", // src path
			FileName: replaceFirstLevelPath(rtkMisc.AdaptationPath(fileInfo.FileName), oldFolder, targetFolder),
		})
	}

	return targetFileList, targetFolderList
}

func getTargetFolder(id, rootPath, folderPath string) string {
	index := uint(0)
	dstPath := folderPath
	for {
		if !rtkMisc.FolderExists(filepath.Join(rootPath, dstPath)) && !folderExistInCache(id, dstPath) {
			return dstPath
		}
		index++
		dstPath = fmt.Sprintf("%s (%d)", folderPath, index)
	}
}

func isSingleLevelDir(path string) bool {
	if path == "" {
		return false
	}

	path = filepath.Clean(path)
	if path == filepath.VolumeName(path)+string(filepath.Separator) {
		return false
	}

	parts := strings.Split(path, string(filepath.Separator))
	if len(parts) > 0 && parts[0] == "" {
		parts = parts[1:]
	}

	return len(parts) == 1 && parts[0] != "" &&
		parts[0] != "." && parts[0] != ".."
}

func replaceFirstLevelPath(oldPath, oldName, newName string) string {
	if oldPath == "" || oldName == "" || newName == "" {
		return oldPath
	}

	oldPath = filepath.Clean(oldPath)
	if oldPath == filepath.VolumeName(oldPath)+string(filepath.Separator) {
		return oldPath
	}

	parts := strings.Split(oldPath, string(filepath.Separator))
	if len(parts) > 0 && parts[0] == "" {
		parts = parts[1:]
	}
	if len(parts) == 0 {
		return oldPath
	}

	if parts[0] == oldName {
		parts[0] = newName
	}

	joined := filepath.Join(parts...)
	if filepath.IsAbs(oldPath) {
		vol := filepath.VolumeName(oldPath)
		if vol != "" {
			joined = vol + string(filepath.Separator) + joined
		} else {
			joined = string(filepath.Separator) + joined
		}
	}
	return joined
}
